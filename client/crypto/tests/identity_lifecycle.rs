use std::collections::HashMap;
use std::sync::Mutex;

use agent_relay_crypto::{
    EncryptedMlsProvider, SecretStore, complete_agent_identity_rotation, create_key_package,
    identity_fingerprint, load_identity, load_or_create_identity, rotate_agent_identity,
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

#[derive(Default)]
struct FailOnceSecretStore {
    values: Mutex<HashMap<String, Vec<u8>>>,
    fail_next_set: Mutex<bool>,
}

impl SecretStore for FailOnceSecretStore {
    fn get(&self, installation_id: &str) -> Result<Option<Vec<u8>>, String> {
        Ok(self
            .values
            .lock()
            .expect("lock secret values")
            .get(installation_id)
            .cloned())
    }

    fn set(&self, installation_id: &str, secret: &[u8]) -> Result<(), String> {
        let mut fail = self.fail_next_set.lock().expect("lock store failure flag");
        if *fail {
            *fail = false;
            return Err("injected credential store failure".into());
        }
        self.values
            .lock()
            .expect("lock secret values")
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

#[test]
fn identity_rotation_recovers_locator_after_credential_store_failure() {
    let directory = tempfile::tempdir().expect("create storage directory");
    let provider = EncryptedMlsProvider::open(directory.path().join("mls.sqlite3"), &[0x73; 32])
        .expect("open encrypted MLS provider");
    let store = FailOnceSecretStore::default();
    let original = load_or_create_identity(&provider, &store, "codex-rotation", b"codex:Codex")
        .expect("create initial identity");
    let original_fingerprint = identity_fingerprint(&original);
    *store.fail_next_set.lock().expect("lock failure flag") = true;

    let error = rotate_agent_identity(&provider, &store, "codex-rotation", b"codex:Codex")
        .expect_err("key locator update should be retriable");
    assert!(error.to_string().contains("credential store failure"));

    let recovered = load_identity(&provider, &store, "codex-rotation", b"codex:Codex")
        .expect("recover the new identity locator from SQLCipher journal");
    assert_ne!(identity_fingerprint(&recovered), original_fingerprint);
    let resumed = rotate_agent_identity(&provider, &store, "codex-rotation", b"codex:Codex")
        .expect("resume the existing rotation journal");
    assert!(resumed.resumed);
    assert_eq!(resumed.fingerprint, identity_fingerprint(&recovered));
    complete_agent_identity_rotation(&provider, &resumed.rotation_id)
        .expect("retire the prior identity key");
}
