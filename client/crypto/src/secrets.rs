use keyring::Entry;
use zeroize::Zeroizing;

const SERVICE: &str = "com.agent-relay.mls-storage-key";

#[derive(Debug, thiserror::Error)]
pub enum StorageKeyError {
    #[error("installation ID must be 1 to 64 ASCII letters, digits, dots, underscores, or hyphens")]
    InvalidInstallationId,
    #[error("platform credential store failed: {0}")]
    Store(String),
    #[error("stored MLS database key has an invalid length")]
    InvalidKeyLength,
    #[error("no MLS database key is provisioned for this installation")]
    MissingKey,
    #[error("operating system random generator failed: {0}")]
    Random(String),
}

pub trait SecretStore {
    fn get(&self, installation_id: &str) -> Result<Option<Vec<u8>>, String>;
    fn set(&self, installation_id: &str, secret: &[u8]) -> Result<(), String>;
}

#[derive(Default)]
pub struct SystemSecretStore;

impl SecretStore for SystemSecretStore {
    fn get(&self, installation_id: &str) -> Result<Option<Vec<u8>>, String> {
        let entry = Entry::new(SERVICE, installation_id).map_err(|error| error.to_string())?;
        match entry.get_secret() {
            Ok(secret) => Ok(Some(secret)),
            Err(keyring::Error::NoEntry) => Ok(None),
            Err(error) => Err(error.to_string()),
        }
    }

    fn set(&self, installation_id: &str, secret: &[u8]) -> Result<(), String> {
        Entry::new(SERVICE, installation_id)
            .and_then(|entry| entry.set_secret(secret))
            .map_err(|error| error.to_string())
    }
}

pub(crate) fn load_identity_public_key(
    store: &impl SecretStore,
    installation_id: &str,
) -> Result<Option<Vec<u8>>, StorageKeyError> {
    validate_installation_id(installation_id)?;
    store
        .get(&identity_store_id(installation_id))
        .map_err(StorageKeyError::Store)
}

pub(crate) fn store_identity_public_key(
    store: &impl SecretStore,
    installation_id: &str,
    public_key: &[u8],
) -> Result<(), StorageKeyError> {
    store
        .set(&identity_store_id(installation_id), public_key)
        .map_err(StorageKeyError::Store)
}

fn identity_store_id(installation_id: &str) -> String {
    format!("identity-mls-pq-draft-v1-{installation_id}")
}

pub fn provision_storage_key(
    store: &impl SecretStore,
    installation_id: &str,
) -> Result<Zeroizing<[u8; 32]>, StorageKeyError> {
    validate_installation_id(installation_id)?;
    if let Some(secret) = store.get(installation_id).map_err(StorageKeyError::Store)? {
        return storage_key(secret);
    }

    let mut candidate = Zeroizing::new([0u8; 32]);
    getrandom::fill(candidate.as_mut())
        .map_err(|error| StorageKeyError::Random(error.to_string()))?;
    store
        .set(installation_id, candidate.as_ref())
        .map_err(StorageKeyError::Store)?;

    Ok(candidate)
}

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

fn validate_installation_id(installation_id: &str) -> Result<(), StorageKeyError> {
    if installation_id.is_empty()
        || installation_id.len() > 64
        || !installation_id
            .bytes()
            .all(|byte| byte.is_ascii_alphanumeric() || b"._-".contains(&byte))
    {
        return Err(StorageKeyError::InvalidInstallationId);
    }
    Ok(())
}

fn storage_key(secret: Vec<u8>) -> Result<Zeroizing<[u8; 32]>, StorageKeyError> {
    let secret = Zeroizing::new(secret);
    let key: [u8; 32] = secret
        .as_slice()
        .try_into()
        .map_err(|_| StorageKeyError::InvalidKeyLength)?;
    Ok(Zeroizing::new(key))
}

#[cfg(test)]
mod tests {
    use std::sync::Mutex;

    use super::*;

    #[derive(Default)]
    struct MemorySecretStore(Mutex<Option<Vec<u8>>>);

    impl SecretStore for MemorySecretStore {
        fn get(&self, _installation_id: &str) -> Result<Option<Vec<u8>>, String> {
            Ok(self.0.lock().expect("lock fake store").clone())
        }

        fn set(&self, _installation_id: &str, secret: &[u8]) -> Result<(), String> {
            *self.0.lock().expect("lock fake store") = Some(secret.to_vec());
            Ok(())
        }
    }

    #[test]
    fn storage_key_is_provisioned_once_and_loaded_without_rotating() {
        let store = MemorySecretStore::default();
        let first = provision_storage_key(&store, "installation-01").expect("create key");
        let second = load_storage_key(&store, "installation-01").expect("load key");

        assert_eq!(first.as_ref(), second.as_ref());
        assert_eq!(
            store
                .0
                .lock()
                .expect("lock fake store")
                .as_ref()
                .unwrap()
                .len(),
            32
        );
    }

    #[test]
    fn invalid_stored_key_is_not_replaced() {
        let store = MemorySecretStore(Mutex::new(Some(vec![1, 2, 3])));

        assert!(matches!(
            load_storage_key(&store, "installation-01"),
            Err(StorageKeyError::InvalidKeyLength)
        ));
        assert_eq!(
            store.0.lock().expect("lock fake store").as_deref(),
            Some([1, 2, 3].as_slice())
        );
    }

    #[test]
    fn installation_id_is_validated_before_accessing_the_store() {
        let store = MemorySecretStore::default();

        assert!(matches!(
            provision_storage_key(&store, "contains spaces"),
            Err(StorageKeyError::InvalidInstallationId)
        ));
        assert!(store.0.lock().expect("lock fake store").is_none());
    }
}
