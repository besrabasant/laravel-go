// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Verifies Signal storage keys persist locally and missing existing keys fail closed.

use agent_relay_signal_crypto::{
    SignalStoreError, open_signal_store_with_secret_store, open_sqlcipher_signal_store,
};
use agent_relay_storage_key::SecretStore;
use libsignal_protocol::IdentityKeyStore;
use std::sync::Mutex;

/// Provides a test-only credential backend that never leaves process memory.
#[derive(Default)]
struct MemorySecretStore(Mutex<Option<Vec<u8>>>);

impl SecretStore for MemorySecretStore {
    /// Retrieves the single test account's secret when provisioned.
    fn get(&self, _account: &str) -> Result<Option<Vec<u8>>, String> {
        Ok(self.0.lock().expect("lock fake credentials").clone())
    }

    /// Stores the test account's secret to simulate an OS credential service.
    fn set(&self, _account: &str, secret: &[u8]) -> Result<(), String> {
        *self.0.lock().expect("lock fake credentials") = Some(secret.to_vec());
        Ok(())
    }
}

/// Reopens one database through the same credential provider and restores its identity.
#[test]
fn installation_credential_key_survives_database_reopen() {
    let directory = tempfile::tempdir().expect("create temporary directory");
    let path = directory.path().join("signal.db");
    let credentials = MemorySecretStore::default();
    let first = open_signal_store_with_secret_store(&path, "codex-local", 101, &credentials)
        .expect("provision first store");
    let identity =
        futures::executor::block_on(first.get_identity_key_pair()).expect("read identity");
    drop(first);
    let restored = open_signal_store_with_secret_store(&path, "codex-local", 202, &credentials)
        .expect("reopen stored database");
    let actual =
        futures::executor::block_on(restored.get_identity_key_pair()).expect("restore identity");
    assert_eq!(actual.serialize(), identity.serialize());
}

/// Refuses to create a replacement key when an existing encrypted database has lost its key.
#[test]
fn existing_database_without_credential_key_is_not_rekeyed() {
    let directory = tempfile::tempdir().expect("create temporary directory");
    let path = directory.path().join("existing.db");
    open_sqlcipher_signal_store(&path, &[0x45; 32], 101).expect("create database");
    let result = open_signal_store_with_secret_store(
        &path,
        "missing-key",
        101,
        &MemorySecretStore::default(),
    );
    assert!(matches!(result, Err(SignalStoreError::Credential(_))));
}
