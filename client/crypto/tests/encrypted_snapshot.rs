// SPDX-License-Identifier: MIT
// Version: 1.0.0

use std::fs;

use agent_relay_crypto::{EncryptedMlsProvider, PQ_CIPHERSUITE};
use openmls::prelude::*;
use openmls_basic_credential::SignatureKeyPair;
use openmls_traits::OpenMlsProvider;

// SNAPSHOT_KEY represents the separately protected credential-store key in this test.
const SNAPSHOT_KEY: [u8; 32] = [0x6d; 32];

// closed_sqlcipher_snapshot_restores_group_state checks backup fidelity with an available key.
#[test]
fn closed_sqlcipher_snapshot_restores_group_state() {
    let directory = tempfile::tempdir().expect("create snapshot directory");
    let source = directory.path().join("source.sqlite3");
    let snapshot = directory.path().join("snapshot.sqlite3");
    let group_id = create_snapshot_group(&source);
    fs::copy(&source, &snapshot).expect("copy closed SQLCipher database");
    let provider = EncryptedMlsProvider::open(&snapshot, &SNAPSHOT_KEY).expect("restore snapshot");
    let restored = MlsGroup::load(provider.storage(), &group_id)
        .expect("load restored MLS group")
        .expect("snapshot contains MLS group state");
    assert_eq!(restored.group_id(), &group_id);
}

// create_snapshot_group writes one MLS group and closes its provider before the snapshot copy.
fn create_snapshot_group(path: &std::path::Path) -> GroupId {
    let provider = EncryptedMlsProvider::open(path, &SNAPSHOT_KEY).expect("open source database");
    let signer = SignatureKeyPair::new(PQ_CIPHERSUITE.into()).expect("create signing key");
    signer
        .store(provider.storage())
        .expect("persist signing key");
    let credential = CredentialWithKey {
        credential: BasicCredential::new(b"snapshot-agent".to_vec()).into(),
        signature_key: signer.to_public_vec().into(),
    };
    let config = MlsGroupCreateConfig::builder()
        .ciphersuite(PQ_CIPHERSUITE)
        .build();
    let group = MlsGroup::new(&provider, &signer, &config, credential).expect("create MLS group");
    group.group_id().clone()
}
