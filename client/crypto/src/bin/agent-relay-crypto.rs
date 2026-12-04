use std::io::{self, Read};
use std::{env, error::Error, fs, path::Path};

use agent_relay_crypto::{
    EncryptedMlsProvider, GroupError, SystemSecretStore, add_member_to_group,
    conversation_group_id, create_group_with_member, create_key_package,
    decrypt_application_message, encrypt_application_message, join_group_from_welcome,
    load_conversation_group, load_identity, load_or_create_identity, load_storage_key,
    process_commit_message, provision_storage_key,
};
use serde::Serialize;
use sha2::{Digest, Sha256};

#[derive(Serialize)]
struct KeyPackageOutput {
    fingerprint: String,
    key_package_hex: String,
}

#[derive(Serialize)]
struct HexOutput {
    value_hex: String,
}

#[derive(Serialize)]
struct GroupOutput {
    group_id_hex: String,
    welcome_hex: String,
    commit_hex: Option<String>,
    group_created: bool,
}

fn main() {
    if let Err(error) = run() {
        eprintln!("{error}");
        std::process::exit(1);
    }
}

fn run() -> Result<(), Box<dyn Error>> {
    let arguments: Vec<String> = env::args().collect();
    match arguments.get(1).map(String::as_str) {
        Some("key-package") if arguments.len() == 5 => create_key_package_command(&arguments),
        Some("invite") if arguments.len() == 7 => invite_command(&arguments),
        Some("join-welcome") if arguments.len() == 6 => join_welcome_command(&arguments),
        Some("invite-stdin") if arguments.len() == 6 => invite_stdin_command(&arguments),
        Some("join-welcome-stdin") if arguments.len() == 5 => join_welcome_stdin_command(&arguments),
        Some("process-commit-stdin") if arguments.len() == 5 => process_commit_stdin_command(&arguments),
        Some("encrypt") if arguments.len() == 7 => encrypt_command(&arguments),
        Some("decrypt") if arguments.len() == 6 => decrypt_command(&arguments),
        Some("encrypt-stdin") if arguments.len() == 6 => encrypt_stdin_command(&arguments),
        Some("decrypt-stdin") if arguments.len() == 5 => decrypt_stdin_command(&arguments),
        _ => Err(
            "invalid command arguments; use key-package, invite, join-welcome, encrypt, decrypt, encrypt-stdin, decrypt-stdin, invite-stdin, join-welcome-stdin, or process-commit-stdin"
                .into(),
        ),
    }
}

fn encrypt_stdin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let conversation_id = parse_conversation_id(&arguments[5])?;
    let mut plaintext = Vec::new();
    io::stdin().read_to_end(&mut plaintext)?;
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let identity = load_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    let mut group = load_conversation_group(&provider, conversation_id)?;
    let ciphertext =
        encrypt_application_message(&mut group, &provider, identity.signer(), &plaintext)?;
    println!(
        "{}",
        serde_json::to_string(&HexOutput {
            value_hex: hex::encode(ciphertext)
        })?
    );
    Ok(())
}

fn decrypt_stdin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let mut ciphertext = Vec::new();
    io::stdin().read_to_end(&mut ciphertext)?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let mut group = load_conversation_group(&provider, conversation_id)?;
    let plaintext = decrypt_application_message(&mut group, &provider, &ciphertext)?;
    println!(
        "{}",
        serde_json::to_string(&HexOutput {
            value_hex: hex::encode(plaintext)
        })?
    );
    Ok(())
}

fn create_key_package_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    prepare_private_database_path(database_path)?;

    let secret_store = SystemSecretStore;
    let storage_key = provision_storage_key(&secret_store, installation_id)?;
    let provider = EncryptedMlsProvider::open(database_path, &storage_key)?;
    set_private_file_permissions(database_path)?;
    let identity = load_or_create_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    let key_package = create_key_package(&provider, &identity)?;
    let fingerprint = Sha256::digest(identity.signer().to_public_vec());

    println!(
        "{}",
        serde_json::to_string(&KeyPackageOutput {
            fingerprint: hex::encode(fingerprint),
            key_package_hex: hex::encode(key_package),
        })?
    );
    Ok(())
}

fn invite_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let conversation_id = parse_conversation_id(&arguments[5])?;
    invite(
        installation_id,
        agent_identity,
        database_path,
        conversation_id,
        hex::decode(&arguments[6])?,
    )
}

fn invite_stdin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let conversation_id = parse_conversation_id(&arguments[5])?;
    let mut key_package = Vec::new();
    io::stdin().read_to_end(&mut key_package)?;
    invite(
        installation_id,
        agent_identity,
        database_path,
        conversation_id,
        key_package,
    )
}

fn invite(
    installation_id: &str,
    agent_identity: &str,
    database_path: &Path,
    conversation_id: u64,
    key_package: Vec<u8>,
) -> Result<(), Box<dyn Error>> {
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let identity = load_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    let (group_id, welcome, commit, group_created) =
        match load_conversation_group(&provider, conversation_id) {
            Ok(mut group) => {
                let (commit, welcome) =
                    add_member_to_group(&provider, &identity, &mut group, &key_package)?;
                (
                    group.group_id().as_slice().to_vec(),
                    welcome,
                    Some(commit),
                    false,
                )
            }
            Err(GroupError::GroupNotFound) => {
                let (group, welcome) = create_group_with_member(
                    &provider,
                    &identity,
                    conversation_group_id(conversation_id),
                    &key_package,
                )?;
                (group.group_id().as_slice().to_vec(), welcome, None, true)
            }
            Err(error) => return Err(error.into()),
        };
    println!(
        "{}",
        serde_json::to_string(&GroupOutput {
            group_id_hex: hex::encode(group_id),
            welcome_hex: hex::encode(welcome),
            commit_hex: commit.map(hex::encode),
            group_created,
        })?
    );
    Ok(())
}

fn process_commit_stdin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let mut commit = Vec::new();
    io::stdin().read_to_end(&mut commit)?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let mut group = load_conversation_group(&provider, conversation_id)?;
    process_commit_message(&mut group, &provider, &commit)?;
    println!(
        "{}",
        serde_json::to_string(&HexOutput {
            value_hex: hex::encode(group.group_id().as_slice())
        })?
    );
    Ok(())
}

fn join_welcome_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    join_welcome(
        installation_id,
        database_path,
        conversation_id,
        hex::decode(&arguments[5])?,
    )
}

fn join_welcome_stdin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let mut welcome = Vec::new();
    io::stdin().read_to_end(&mut welcome)?;
    join_welcome(installation_id, database_path, conversation_id, welcome)
}

fn join_welcome(
    installation_id: &str,
    database_path: &Path,
    conversation_id: u64,
    welcome: Vec<u8>,
) -> Result<(), Box<dyn Error>> {
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let group =
        join_group_from_welcome(&provider, &conversation_group_id(conversation_id), &welcome)?;
    println!(
        "{}",
        serde_json::to_string(&HexOutput {
            value_hex: hex::encode(group.group_id().as_slice()),
        })?
    );
    Ok(())
}

fn encrypt_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let conversation_id = parse_conversation_id(&arguments[5])?;
    let plaintext = hex::decode(&arguments[6])?;
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let identity = load_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    let mut group = load_conversation_group(&provider, conversation_id)?;
    let ciphertext =
        encrypt_application_message(&mut group, &provider, identity.signer(), &plaintext)?;
    println!(
        "{}",
        serde_json::to_string(&HexOutput {
            value_hex: hex::encode(ciphertext),
        })?
    );
    Ok(())
}

fn decrypt_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let ciphertext = hex::decode(&arguments[5])?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let mut group = load_conversation_group(&provider, conversation_id)?;
    let plaintext = decrypt_application_message(&mut group, &provider, &ciphertext)?;
    println!(
        "{}",
        serde_json::to_string(&HexOutput {
            value_hex: hex::encode(plaintext),
        })?
    );
    Ok(())
}

fn open_existing_provider(
    installation_id: &str,
    database_path: &Path,
) -> Result<(EncryptedMlsProvider, SystemSecretStore), Box<dyn Error>> {
    prepare_private_database_path(database_path)?;
    let secret_store = SystemSecretStore;
    let storage_key = load_storage_key(&secret_store, installation_id)?;
    let provider = EncryptedMlsProvider::open(database_path, &storage_key)?;
    set_private_file_permissions(database_path)?;
    Ok((provider, secret_store))
}

fn parse_conversation_id(value: &str) -> Result<u64, Box<dyn Error>> {
    let conversation_id = value.parse::<u64>()?;
    if conversation_id == 0 {
        return Err("conversation ID must be positive".into());
    }
    Ok(conversation_id)
}

fn prepare_private_database_path(path: &Path) -> Result<(), Box<dyn Error>> {
    let parent = path
        .parent()
        .ok_or("database path must have a parent directory")?;
    fs::create_dir_all(parent)?;
    set_private_directory_permissions(parent)?;
    if path.exists() {
        set_private_file_permissions(path)?;
    }
    Ok(())
}

#[cfg(unix)]
fn set_private_directory_permissions(path: &Path) -> Result<(), Box<dyn Error>> {
    use std::os::unix::fs::PermissionsExt;
    fs::set_permissions(path, fs::Permissions::from_mode(0o700))?;
    Ok(())
}

#[cfg(not(unix))]
fn set_private_directory_permissions(_path: &Path) -> Result<(), Box<dyn Error>> {
    Ok(())
}

#[cfg(unix)]
fn set_private_file_permissions(path: &Path) -> Result<(), Box<dyn Error>> {
    use std::os::unix::fs::PermissionsExt;
    fs::set_permissions(path, fs::Permissions::from_mode(0o600))?;
    Ok(())
}

#[cfg(not(unix))]
fn set_private_file_permissions(_path: &Path) -> Result<(), Box<dyn Error>> {
    Ok(())
}
