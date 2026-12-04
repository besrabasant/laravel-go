use std::collections::HashMap;
use std::sync::Mutex;

use agent_relay_crypto::{
    EncryptedMlsProvider, SecretStore, create_key_package, load_or_create_identity,
};

#[derive(Default)]
struct MemorySecretStore(Mutex<HashMap<String, Vec<u8>>>);

impl SecretStore for MemorySecretStore {
    fn get(&self, installation_id: &str) -> Result<Option<Vec<u8>>, String> {
        Ok(self
            .0
            .lock()
            .expect("lock fake secret store")
            .get(installation_id)
            .cloned())
    }

    fn set(&self, installation_id: &str, secret: &[u8]) -> Result<(), String> {
        self.0
            .lock()
            .expect("lock fake secret store")
            .insert(installation_id.to_owned(), secret.to_vec());
        Ok(())
    }
}

#[test]
fn identity_and_signed_key_package_survive_provider_reopen() {
    let directory = tempfile::tempdir().expect("create storage directory");
    let path = directory.path().join("mls.sqlite3");
    let store = MemorySecretStore::default();
    let first_public_key;

    {
        let provider = EncryptedMlsProvider::open(&path, &[0x71; 32]).expect("open provider");
        let identity = load_or_create_identity(&provider, &store, "codex-01", b"agent-codex")
            .expect("create persistent identity");
        first_public_key = identity.signer().to_public_vec();

        let package = create_key_package(&provider, &identity).expect("create key package");
        assert!(!package.is_empty());
    }

    let provider = EncryptedMlsProvider::open(&path, &[0x71; 32]).expect("reopen provider");
    let identity = load_or_create_identity(&provider, &store, "codex-01", b"agent-codex")
        .expect("load persistent identity");
    assert_eq!(identity.signer().to_public_vec(), first_public_key);
    assert!(
        !create_key_package(&provider, &identity)
            .expect("create replenished key package")
            .is_empty()
    );
}

#[test]
fn missing_encrypted_identity_does_not_silently_create_a_replacement() {
    let directory = tempfile::tempdir().expect("create storage directory");
    let store = MemorySecretStore::default();
    let first_provider =
        EncryptedMlsProvider::open(directory.path().join("first.sqlite3"), &[0x71; 32])
            .expect("open initial provider");
    let _identity = load_or_create_identity(&first_provider, &store, "codex-01", b"agent-codex")
        .expect("create persistent identity");

    let replacement_provider =
        EncryptedMlsProvider::open(directory.path().join("replacement.sqlite3"), &[0x72; 32])
            .expect("open empty replacement provider");
    let error =
        match load_or_create_identity(&replacement_provider, &store, "codex-01", b"agent-codex") {
            Ok(_) => panic!("lost signing key must fail closed"),
            Err(error) => error,
        };
    assert!(
        error
            .to_string()
            .contains("no matching private signing key")
    );
}
