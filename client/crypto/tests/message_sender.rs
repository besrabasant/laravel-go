// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! The helper must report who signed a message from MLS state, not from the
//! relay, and keep that proof across redelivery.

use agent_relay_crypto::{
    AgentIdentity, EncryptedMlsProvider, SecretStore, cache_sent_application_message,
    conversation_group_id, create_group_with_member, create_key_package,
    decrypt_authenticated_message_once, encrypt_application_message, join_group_from_welcome,
    load_conversation_group, load_or_create_identity,
};
use openmls::prelude::{
    LeafNodeParameters, MlsMessageIn, ProcessedMessageContent, tls_codec::Deserialize,
    tls_codec::Serialize,
};
use sha2::{Digest, Sha256};
use std::{collections::HashMap, sync::Mutex};

/// In-memory storage-key store for test installations.
#[derive(Default)]
struct MemorySecretStore(Mutex<HashMap<String, Vec<u8>>>);

impl SecretStore for MemorySecretStore {
    fn get(&self, installation_id: &str) -> Result<Option<Vec<u8>>, String> {
        Ok(self.0.lock().expect("lock").get(installation_id).cloned())
    }

    fn set(&self, installation_id: &str, secret: &[u8]) -> Result<(), String> {
        self.0
            .lock()
            .expect("lock")
            .insert(installation_id.to_owned(), secret.to_vec());
        Ok(())
    }
}

/// One test installation: its encrypted state and MLS identity.
struct Installation {
    _directory: tempfile::TempDir,
    provider: EncryptedMlsProvider,
    identity: AgentIdentity,
}

/// Opens a fresh installation whose credential identity is `agent`.
fn installation(agent: &[u8], key: u8) -> Installation {
    let directory = tempfile::tempdir().expect("create storage directory");
    let provider = EncryptedMlsProvider::open(directory.path().join("mls.sqlite3"), &[key; 32])
        .expect("open encrypted state");
    let identity = load_or_create_identity(&provider, &MemorySecretStore::default(), "id", agent)
        .expect("create identity");
    Installation {
        _directory: directory,
        provider,
        identity,
    }
}

/// The pin-form fingerprint of an installation's signing key.
fn fingerprint(installation: &Installation) -> String {
    hex::encode(Sha256::digest(
        installation.identity.credential().signature_key.as_slice(),
    ))
}

#[test]
fn decrypt_reports_the_mls_signer_and_keeps_it_for_redelivery() {
    let alice = installation(b"codex:alice", 0x11);
    let bob = installation(b"claude:bob", 0x22);
    let package = create_key_package(&bob.provider, &bob.identity).expect("key package");
    let (mut group, welcome) = create_group_with_member(
        &alice.provider,
        &alice.identity,
        conversation_group_id(7),
        &package,
    )
    .expect("create group");
    join_group_from_welcome(&bob.provider, &conversation_group_id(7), &welcome).expect("join");
    let wire =
        encrypt_application_message(&mut group, &alice.provider, alice.identity.signer(), b"hi")
            .expect("encrypt");

    let first = decrypt_authenticated_message_once(&bob.provider, 31, 7, &wire).expect("decrypt");
    let sender = first.sender.clone().expect("sender is proven");
    assert_eq!(sender.identity, "codex:alice");
    assert_eq!(sender.fingerprint, fingerprint(&alice));
    let again = decrypt_authenticated_message_once(&bob.provider, 31, 7, &wire).expect("redeliver");
    assert_eq!(again, first);
}

#[test]
fn a_receipt_without_a_recorded_sender_reports_none() {
    let alice = installation(b"codex:alice", 0x11);
    cache_sent_application_message(&alice.provider, 40, 7, b"wire", b"own text")
        .expect("cache own history");
    let message = decrypt_authenticated_message_once(&alice.provider, 40, 7, b"wire")
        .expect("read cached history");
    assert_eq!(message.plaintext, b"own text");
    assert_eq!(message.sender, None);
}

#[test]
fn a_message_from_an_earlier_epoch_never_reports_a_sender() {
    let alice = installation(b"codex:alice", 0x11);
    let bob = installation(b"claude:bob", 0x22);
    let package = create_key_package(&bob.provider, &bob.identity).expect("key package");
    let (mut group, welcome) = create_group_with_member(
        &alice.provider,
        &alice.identity,
        conversation_group_id(7),
        &package,
    )
    .expect("create group");
    join_group_from_welcome(&bob.provider, &conversation_group_id(7), &welcome).expect("join");
    let wire =
        encrypt_application_message(&mut group, &alice.provider, alice.identity.signer(), b"hi")
            .expect("encrypt");
    let commit = group
        .self_update(
            &alice.provider,
            alice.identity.signer(),
            LeafNodeParameters::default(),
        )
        .expect("self update")
        .into_commit()
        .tls_serialize_detached()
        .expect("encode commit");
    group
        .merge_pending_commit(&alice.provider)
        .expect("merge own commit");
    advance_epoch(&bob, &commit);

    let result = decrypt_authenticated_message_once(&bob.provider, 32, 7, &wire);
    assert!(result.is_err() || result.expect("decrypt").sender.is_none());
}

/// Processes and merges a commit in the installation's conversation 7.
fn advance_epoch(installation: &Installation, commit: &[u8]) {
    let mut group = load_conversation_group(&installation.provider, 7).expect("load group");
    let message = MlsMessageIn::tls_deserialize_exact(commit).expect("decode commit");
    let processed = group
        .process_message(
            &installation.provider,
            message
                .try_into_protocol_message()
                .expect("protocol message"),
        )
        .expect("process commit");
    let ProcessedMessageContent::StagedCommitMessage(staged) = processed.into_content() else {
        panic!("not a commit");
    };
    group
        .merge_staged_commit(&installation.provider, *staged)
        .expect("merge commit");
}
