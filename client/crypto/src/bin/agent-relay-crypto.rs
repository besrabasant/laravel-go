use std::{env, error::Error, fs, path::Path};

use agent_relay_crypto::{
    EncryptedMlsProvider, SystemSecretStore, conversation_group_id, create_group_with_member,
    create_key_package, decrypt_application_message, encrypt_application_message,
    join_group_from_welcome, load_conversation_group, load_identity, load_or_create_identity,
    load_storage_key, provision_storage_key,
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
        Some("encrypt") if arguments.len() == 7 => encrypt_command(&arguments),
        Some("decrypt") if arguments.len() == 6 => decrypt_command(&arguments),
        _ => Err(
            "invalid command arguments; use key-package, invite, join-welcome, encrypt, or decrypt"
                .into(),
        ),
    }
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
    let key_package = hex::decode(&arguments[6])?;
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let identity = load_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    let (group, welcome) = create_group_with_member(
        &provider,
        &identity,
        conversation_group_id(conversation_id),
        &key_package,
    )?;
    println!(
        "{}",
        serde_json::to_string(&GroupOutput {
            group_id_hex: hex::encode(group.group_id().as_slice()),
            welcome_hex: hex::encode(welcome),
        })?
    );
    Ok(())
}

fn join_welcome_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let welcome = hex::decode(&arguments[5])?;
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
