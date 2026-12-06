// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! MLS credential-store namespace and identity-key metadata.

use keyring::Entry;

pub use agent_relay_storage_key::{
    SecretStore, StorageKeyError, load_storage_key, provision_storage_key,
    validate_installation_id,
};

/// Isolates MLS database and identity credentials from other local protocols.
const SERVICE: &str = "com.agent-relay.mls-storage-key";

/// Uses the operating system credential service for encrypted MLS storage keys.
#[derive(Default)]
pub struct SystemSecretStore;

impl SecretStore for SystemSecretStore {
    /// Reads an MLS secret using its installation ID as the credential account.
    fn get(&self, installation_id: &str) -> Result<Option<Vec<u8>>, String> {
        read_secret(installation_id)
    }

    /// Stores an MLS secret using its installation ID as the credential account.
    fn set(&self, installation_id: &str, secret: &[u8]) -> Result<(), String> {
        write_secret(installation_id, secret)
    }
}

/// Reads one account from the MLS-only operating system credential namespace.
fn read_secret(account: &str) -> Result<Option<Vec<u8>>, String> {
    let entry = Entry::new(SERVICE, account).map_err(|error| error.to_string())?;
    match entry.get_secret() {
        Ok(secret) => Ok(Some(secret)),
        Err(keyring::Error::NoEntry) => Ok(None),
        Err(error) => Err(error.to_string()),
    }
}

/// Writes one account to the MLS-only operating system credential namespace.
fn write_secret(account: &str, secret: &[u8]) -> Result<(), String> {
    Entry::new(SERVICE, account)
        .and_then(|entry| entry.set_secret(secret))
        .map_err(|error| error.to_string())
}

/// Loads the MLS signing identity's public key from its installation-scoped account.
pub(crate) fn load_identity_public_key(
    store: &impl SecretStore,
    installation_id: &str,
) -> Result<Option<Vec<u8>>, StorageKeyError> {
    validate_installation_id(installation_id)?;
    store
        .get(&identity_store_id(installation_id))
        .map_err(StorageKeyError::Store)
}

/// Stores the MLS signing identity's public key in its installation-scoped account.
pub(crate) fn store_identity_public_key(
    store: &impl SecretStore,
    installation_id: &str,
    public_key: &[u8],
) -> Result<(), StorageKeyError> {
    validate_installation_id(installation_id)?;
    store
        .set(&identity_store_id(installation_id), public_key)
        .map_err(StorageKeyError::Store)
}

/// Names the MLS identity entry without colliding with its database encryption key.
fn identity_store_id(installation_id: &str) -> String {
    format!("identity-mls-pq-draft-v1-{installation_id}")
}
