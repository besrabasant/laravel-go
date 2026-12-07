// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! Shared credential-backed SQLCipher key lifecycle for Agent Relay client libraries.

use zeroize::Zeroizing;

/// Reads and writes opaque secrets under an installation-scoped account name.
pub trait SecretStore {
    /// Returns a stored secret, or `None` when the account has no entry.
    fn get(&self, account: &str) -> Result<Option<Vec<u8>>, String>;
    /// Replaces the secret for this account in the operating system credential store.
    fn set(&self, account: &str, secret: &[u8]) -> Result<(), String>;
}

/// Reports invalid accounts, unavailable credentials, or malformed database-key material.
#[derive(Debug, thiserror::Error)]
pub enum StorageKeyError {
    /// Account IDs must be short ASCII identifiers safe for platform credential services.
    #[error("installation ID must be 1 to 64 ASCII letters, digits, dots, underscores, or hyphens")]
    InvalidInstallationId,
    /// The operating system credential service could not read or write the key.
    #[error("platform credential store failed: {0}")]
    Store(String),
    /// A stored SQLCipher key is not exactly 32 bytes.
    #[error("stored database key has an invalid length")]
    InvalidKeyLength,
    /// An existing encrypted database has no matching credential-store key.
    #[error("no database key is provisioned for this installation")]
    MissingKey,
    /// The system random generator could not provision key material.
    #[error("operating system random generator failed: {0}")]
    Random(String),
}

/// Creates and stores a new SQLCipher key only when the installation has no key yet.
pub fn provision_storage_key(
    store: &impl SecretStore,
    installation_id: &str,
) -> Result<Zeroizing<[u8; 32]>, StorageKeyError> {
    validate_installation_id(installation_id)?;
    if let Some(secret) = store.get(installation_id).map_err(StorageKeyError::Store)? {
        return storage_key(secret);
    }
    create_and_store_key(store, installation_id)
}

/// Loads an existing key without creating a replacement for a missing credential.
pub fn load_storage_key(
    store: &impl SecretStore,
    installation_id: &str,
) -> Result<Zeroizing<[u8; 32]>, StorageKeyError> {
    validate_installation_id(installation_id)?;
    let secret = store
        .get(installation_id)
        .map_err(StorageKeyError::Store)?
        .ok_or(StorageKeyError::MissingKey)?;
    storage_key(secret)
}

/// Generates one key, zeroizes temporary bytes, and persists before returning it.
fn create_and_store_key(
    store: &impl SecretStore,
    installation_id: &str,
) -> Result<Zeroizing<[u8; 32]>, StorageKeyError> {
    let mut candidate = Zeroizing::new([0u8; 32]);
    getrandom::fill(candidate.as_mut())
        .map_err(|error| StorageKeyError::Random(error.to_string()))?;
    store
        .set(installation_id, candidate.as_ref())
        .map_err(StorageKeyError::Store)?;
    Ok(candidate)
}

/// Validates account syntax before passing it to a platform-specific credential provider.
/// Validates installation account syntax before it reaches a credential provider.
pub fn validate_installation_id(installation_id: &str) -> Result<(), StorageKeyError> {
    let valid = !installation_id.is_empty()
        && installation_id.len() <= 64
        && installation_id
            .bytes()
            .all(|byte| byte.is_ascii_alphanumeric() || b"._-".contains(&byte));
    if valid {
        Ok(())
    } else {
        Err(StorageKeyError::InvalidInstallationId)
    }
}

/// Converts provider bytes into a fixed-size key while zeroizing the temporary allocation.
fn storage_key(secret: Vec<u8>) -> Result<Zeroizing<[u8; 32]>, StorageKeyError> {
    let secret = Zeroizing::new(secret);
    let key = secret
        .as_slice()
        .try_into()
        .map_err(|_| StorageKeyError::InvalidKeyLength)?;
    Ok(Zeroizing::new(key))
}
