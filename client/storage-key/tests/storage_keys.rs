// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! Verifies shared storage-key creation, retrieval, and fail-closed validation.

use agent_relay_storage_key::{
    SecretStore, StorageKeyError, load_storage_key, provision_storage_key,
};
use std::sync::Mutex;

/// Provides isolated in-memory credentials for deterministic key lifecycle tests.
#[derive(Default)]
struct MemorySecretStore(Mutex<Option<Vec<u8>>>);

impl SecretStore for MemorySecretStore {
    /// Returns the test store's current account value.
    fn get(&self, _account: &str) -> Result<Option<Vec<u8>>, String> {
        Ok(self.0.lock().expect("lock fake store").clone())
    }

    /// Replaces the test store's current account value.
    fn set(&self, _account: &str, secret: &[u8]) -> Result<(), String> {
        *self.0.lock().expect("lock fake store") = Some(secret.to_vec());
        Ok(())
    }
}

/// Provisions one random key and retrieves the same key without rotation.
#[test]
fn storage_key_is_provisioned_once_and_loaded_without_rotating() {
    let store = MemorySecretStore::default();
    let first = provision_storage_key(&store, "installation-01").expect("create key");
    let second = load_storage_key(&store, "installation-01").expect("load key");
    assert_eq!(first.as_ref(), second.as_ref());
}

/// Refuses to replace an invalid credential value with new key material.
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

/// Validates an installation ID before the credential backend receives any access.
#[test]
fn invalid_installation_id_does_not_touch_the_store() {
    let store = MemorySecretStore::default();
    assert!(matches!(
        provision_storage_key(&store, "contains spaces"),
        Err(StorageKeyError::InvalidInstallationId)
    ));
    assert!(store.0.lock().expect("lock fake store").is_none());
}
