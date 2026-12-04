use std::{env, error::Error, fs, path::Path};

use agent_relay_crypto::{
    EncryptedMlsProvider, SystemSecretStore, create_key_package, load_or_create_identity,
    provision_storage_key,
};
use serde::Serialize;
use sha2::{Digest, Sha256};

#[derive(Serialize)]
struct KeyPackageOutput {
    fingerprint: String,
    key_package_hex: String,
}

fn main() {
    if let Err(error) = run() {
        eprintln!("{error}");
        std::process::exit(1);
    }
}

fn run() -> Result<(), Box<dyn Error>> {
    let arguments: Vec<String> = env::args().collect();
    if arguments.len() != 5 || arguments[1] != "key-package" {
        return Err("usage: agent-relay-crypto key-package <installation-id> <agent-identity> <database-path>".into());
    }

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
