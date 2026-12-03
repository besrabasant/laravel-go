use agent_relay_crypto::EncryptedMlsProvider;
use openmls::prelude::*;
use openmls_basic_credential::SignatureKeyPair;
use openmls_traits::OpenMlsProvider;

const KEY: [u8; 32] = [0x42; 32];

fn identity(provider: &impl OpenMlsProvider) -> (CredentialWithKey, SignatureKeyPair) {
    let suite = Ciphersuite::MLS_128_DHKEMX25519_AES128GCM_SHA256_Ed25519;
    let signer = SignatureKeyPair::new(suite.into()).expect("create signing key");
    signer
        .store(provider.storage())
        .expect("persist signing key");
    (
        CredentialWithKey {
            credential: BasicCredential::new(b"persistent-agent".to_vec()).into(),
            signature_key: signer.to_public_vec().into(),
        },
        signer,
    )
}

#[test]
fn encrypted_storage_survives_reopen_and_rejects_a_wrong_key() {
    let directory = tempfile::tempdir().expect("create temporary directory");
    let path = directory.path().join("mls-state.sqlite3");
    let group_id = {
        let provider = EncryptedMlsProvider::open(&path, &KEY).expect("open encrypted storage");
        let (credential, signer) = identity(&provider);
        let config = MlsGroupCreateConfig::builder()
            .ciphersuite(Ciphersuite::MLS_128_DHKEMX25519_AES128GCM_SHA256_Ed25519)
            .build();
        let group =
            MlsGroup::new(&provider, &signer, &config, credential).expect("persist group state");
        group.group_id().clone()
    };

    {
        let provider = EncryptedMlsProvider::open(&path, &KEY).expect("reopen encrypted storage");
        let group = MlsGroup::load(provider.storage(), &group_id)
            .expect("load group state")
            .expect("group state exists after reopen");
        assert_eq!(group.group_id(), &group_id);
    }

    let database_bytes = std::fs::read(&path).expect("read encrypted database file");
    assert!(!database_bytes.starts_with(b"SQLite format 3"));

    let wrong_key = [0x24; 32];
    assert!(EncryptedMlsProvider::open(&path, &wrong_key).is_err());
}
