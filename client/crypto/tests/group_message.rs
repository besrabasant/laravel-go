use agent_relay_crypto::{
    EncryptedMlsProvider, SecretStore, add_member_to_group, cache_sent_application_message,
    complete_application_message, conversation_group_id, create_group_member_removal,
    create_group_with_member, create_key_package, decrypt_application_message,
    decrypt_application_message_once, encrypt_application_message,
    encrypt_application_message_once, forget_conversation, forget_peer_pin,
    join_group_from_welcome, load_conversation_group, load_or_create_identity, local_state,
    peer_fingerprint, pending_application_outbox, pin_peer_identity, process_commit_message,
    process_commit_message_once, reject_application_message, rotate_peer_identity_pin,
};
use openmls::prelude::*;
use openmls_basic_credential::SignatureKeyPair;
use sha2::Digest;
use std::{collections::HashMap, sync::Mutex};
use tls_codec::Serialize;

#[derive(Default)]
struct MemorySecretStore(Mutex<HashMap<String, Vec<u8>>>);

impl SecretStore for MemorySecretStore {
    fn get(&self, installation_id: &str) -> Result<Option<Vec<u8>>, String> {
        Ok(self
            .0
            .lock()
            .expect("lock test secret store")
            .get(installation_id)
            .cloned())
    }

    fn set(&self, installation_id: &str, secret: &[u8]) -> Result<(), String> {
        self.0
            .lock()
            .expect("lock test secret store")
            .insert(installation_id.to_owned(), secret.to_vec());
        Ok(())
    }
}

fn credential(
    identity: &[u8],
    provider: &impl OpenMlsProvider,
) -> (CredentialWithKey, SignatureKeyPair) {
    let credential = BasicCredential::new(identity.to_vec());
    let signer =
        SignatureKeyPair::new(Ciphersuite::MLS_256_MLKEM1024_AES256GCM_SHA384_MLDSA87.into())
            .expect("create signing key");
    signer.store(provider.storage()).expect("store signing key");
    (
        CredentialWithKey {
            credential: credential.into(),
            signature_key: signer.to_public_vec().into(),
        },
        signer,
    )
}

#[test]
fn relay_payload_is_opaque_and_only_group_members_decrypt_it() {
    let alice_directory = tempfile::tempdir().expect("create Alice storage directory");
    let bob_directory = tempfile::tempdir().expect("create Bob storage directory");
    let mallory_directory = tempfile::tempdir().expect("create outsider storage directory");
    let carol_directory = tempfile::tempdir().expect("create Carol storage directory");
    let group_config = MlsGroupCreateConfig::builder()
        .ciphersuite(Ciphersuite::MLS_256_MLKEM1024_AES256GCM_SHA384_MLDSA87)
        .use_ratchet_tree_extension(true)
        .build();
    let alice_provider =
        EncryptedMlsProvider::open(alice_directory.path().join("mls.sqlite3"), &[0x11; 32])
            .expect("open Alice encrypted state");
    let bob_provider =
        EncryptedMlsProvider::open(bob_directory.path().join("mls.sqlite3"), &[0x22; 32])
            .expect("open Bob encrypted state");
    let mallory_provider =
        EncryptedMlsProvider::open(mallory_directory.path().join("mls.sqlite3"), &[0x33; 32])
            .expect("open outsider encrypted state");
    let carol_provider =
        EncryptedMlsProvider::open(carol_directory.path().join("mls.sqlite3"), &[0x44; 32])
            .expect("open Carol encrypted state");
    let alice_identity = load_or_create_identity(
        &alice_provider,
        &MemorySecretStore::default(),
        "alice-installation",
        b"agent-codex",
    )
    .expect("create Alice MLS identity");
    let bob_identity = load_or_create_identity(
        &bob_provider,
        &MemorySecretStore::default(),
        "bob-installation",
        b"agent-claude",
    )
    .expect("create Bob MLS identity");
    let (mallory_credential, mallory_signer) = credential(b"outsider", &mallory_provider);

    let bob_key_package =
        create_key_package(&bob_provider, &bob_identity).expect("build Bob key package");
    let (mut alice_group, welcome) = create_group_with_member(
        &alice_provider,
        &alice_identity,
        conversation_group_id(1),
        &bob_key_package,
    )
    .expect("create group and invite Bob");
    let mut bob_group = join_group_from_welcome(&bob_provider, &conversation_group_id(1), &welcome)
        .expect("join group from Welcome");

    let carol_identity = load_or_create_identity(
        &carol_provider,
        &MemorySecretStore::default(),
        "carol-installation",
        b"agent-antigravity",
    )
    .expect("create Carol MLS identity");
    let carol_key_package =
        create_key_package(&carol_provider, &carol_identity).expect("build Carol KeyPackage");
    let (commit, carol_welcome) = add_member_to_group(
        &alice_provider,
        &alice_identity,
        &mut alice_group,
        &carol_key_package,
    )
    .expect("add Carol and create an MLS Commit");
    process_commit_message(&mut bob_group, &bob_provider, &commit)
        .expect("apply Carol membership Commit on Bob");
    let mut carol_group =
        join_group_from_welcome(&carol_provider, &conversation_group_id(1), &carol_welcome)
            .expect("join Carol from Welcome after the Commit");

    let plaintext = b"Please review the secure enrollment flow.";
    let queued = encrypt_application_message_once(
        &alice_provider,
        &alice_identity,
        "retry-405",
        1,
        plaintext,
    )
    .expect("encrypt and persist message before relay delivery");
    let wire = queued.ciphertext;
    assert_eq!(queued.existing_message_id, None);
    let pending = pending_application_outbox(&alice_provider).expect("read pending app outbox");
    assert_eq!(pending.len(), 1);
    assert_eq!(pending[0].idempotency_key, "retry-405");
    assert_eq!(pending[0].conversation_id, 1);
    let retried = encrypt_application_message_once(
        &alice_provider,
        &alice_identity,
        "retry-405",
        1,
        plaintext,
    )
    .expect("retry uses the exact persisted MLS ciphertext");
    assert_eq!(retried.ciphertext, wire);
    assert_eq!(retried.existing_message_id, None);
    assert!(
        encrypt_application_message_once(
            &alice_provider,
            &alice_identity,
            "retry-405",
            1,
            b"different plaintext",
        )
        .is_err()
    );
    complete_application_message(&alice_provider, "retry-405", 405)
        .expect("atomically record relay acceptance and sender history");
    assert!(
        pending_application_outbox(&alice_provider)
            .expect("read completed app outbox")
            .is_empty()
    );
    let delivered_retry = encrypt_application_message_once(
        &alice_provider,
        &alice_identity,
        "retry-405",
        1,
        plaintext,
    )
    .expect("delivered idempotency key resolves to its relay message ID");
    assert_eq!(delivered_retry.existing_message_id, Some(405));
    assert!(delivered_retry.ciphertext.is_empty());
    cache_sent_application_message(&alice_provider, 405, 1, &wire, plaintext)
        .expect("cache accepted sender history locally");
    assert_eq!(
        decrypt_application_message_once(&alice_provider, 405, 1, &wire)
            .expect("sender history is read from the local receipt cache"),
        plaintext
    );
    assert!(
        !wire
            .windows(plaintext.len())
            .any(|window| window == plaintext)
    );

    let decrypted = decrypt_application_message_once(&bob_provider, 404, 1, &wire)
        .expect("decrypt for group member");
    assert_eq!(decrypted, plaintext);
    assert_eq!(
        decrypt_application_message_once(&bob_provider, 404, 1, &wire)
            .expect("redelivered application message returns cached plaintext"),
        plaintext
    );
    assert!(decrypt_application_message_once(&bob_provider, 404, 1, b"different payload").is_err());
    let post_commit_wire = encrypt_application_message(
        &mut alice_group,
        &alice_provider,
        alice_identity.signer(),
        b"The group membership was updated.",
    )
    .expect("encrypt after group update");
    assert_eq!(
        decrypt_application_message(&mut bob_group, &bob_provider, &post_commit_wire)
            .expect("Bob processes the membership update"),
        b"The group membership was updated."
    );
    assert_eq!(
        decrypt_application_message(&mut carol_group, &carol_provider, &post_commit_wire)
            .expect("Carol starts in the updated group"),
        b"The group membership was updated."
    );

    let epoch_before_removal = alice_group.epoch().as_u64();
    let authenticator_before_removal = alice_group.epoch_authenticator().as_slice().to_vec();
    create_group_member_removal(&alice_provider, &alice_identity, 1, 2, "agent-claude")
        .expect("remove Bob from the group and durably queue the Commit");
    let pending = alice_provider
        .pending_lifecycle_outbox()
        .expect("read removal outbox");
    assert_eq!(pending.len(), 1);
    assert_eq!(pending[0].kind, "removal");
    let removal_commit = hex::decode(&pending[0].payload_hex).expect("decode queued Commit");
    process_commit_message(&mut bob_group, &bob_provider, &removal_commit)
        .expect("Bob authenticates the removal Commit");
    process_commit_message(&mut carol_group, &carol_provider, &removal_commit)
        .expect("Carol authenticates the removal Commit");
    let mut alice_group = load_conversation_group(&alice_provider, 1).expect("reload Alice group");
    assert_eq!(alice_group.epoch().as_u64(), epoch_before_removal + 1);
    assert_ne!(
        alice_group.epoch_authenticator().as_slice(),
        authenticator_before_removal
    );
    assert_eq!(carol_group.epoch(), alice_group.epoch());
    assert_eq!(
        carol_group.epoch_authenticator().as_slice(),
        alice_group.epoch_authenticator().as_slice()
    );
    assert_ne!(
        bob_group.epoch_authenticator().as_slice(),
        alice_group.epoch_authenticator().as_slice()
    );
    let after_removal = encrypt_application_message(
        &mut alice_group,
        &alice_provider,
        alice_identity.signer(),
        b"Only remaining members may read this.",
    )
    .expect("encrypt after removal");
    assert!(decrypt_application_message(&mut bob_group, &bob_provider, &after_removal).is_err());
    assert_eq!(
        decrypt_application_message(&mut carol_group, &carol_provider, &after_removal)
            .expect("remaining member decrypts post-removal message"),
        b"Only remaining members may read this."
    );

    let mut mallory_group = MlsGroup::new(
        &mallory_provider,
        &mallory_signer,
        &group_config,
        mallory_credential,
    )
    .expect("create outsider group");
    assert!(decrypt_application_message(&mut mallory_group, &mallory_provider, &wire).is_err());

    let second_bob_identity = load_or_create_identity(
        &bob_provider,
        &MemorySecretStore::default(),
        "bob-second-installation",
        b"agent-claude-second-device",
    )
    .expect("create second Bob device identity");
    let second_key_package = create_key_package(&bob_provider, &second_bob_identity)
        .expect("build second Bob KeyPackage");
    let wrong_conversation_id = GroupId::from_slice(b"conversation-02");
    let (_, mismatched_welcome) = create_group_with_member(
        &alice_provider,
        &alice_identity,
        wrong_conversation_id.clone(),
        &second_key_package,
    )
    .expect("create second conversation group");
    assert!(
        join_group_from_welcome(
            &bob_provider,
            &GroupId::from_slice(b"conversation-03"),
            &mismatched_welcome,
        )
        .is_err()
    );

    encrypt_application_message_once(
        &alice_provider,
        &alice_identity,
        "refused-406",
        1,
        b"to a gone conversation",
    )
    .expect("queue a message the relay will refuse");
    reject_application_message(&alice_provider, "refused-406", "forbidden")
        .expect("set the refused message aside");
    reject_application_message(&alice_provider, "refused-406", "forbidden")
        .expect("setting it aside again is harmless");
    assert!(
        pending_application_outbox(&alice_provider)
            .expect("read app outbox after the refusal")
            .is_empty()
    );
    assert!(reject_application_message(&alice_provider, "retry-405", "forbidden").is_err());

    pin_peer_identity(&alice_provider, 2, "Bob", &"ab".repeat(32))
        .expect("pin Bob before the relay is replaced");
    let state = local_state(&alice_provider).expect("list local state");
    let held = state
        .conversations
        .iter()
        .find(|c| c.conversation_id == 1)
        .expect("conversation 1 is held");
    assert!(
        held.members
            .as_ref()
            .is_some_and(|members| members.iter().any(|name| name == "agent-codex"))
    );
    assert_eq!(state.pins.len(), 1);
    forget_conversation(&alice_provider, 1).expect("forget conversation 1");
    forget_peer_pin(&alice_provider, 2).expect("forget Bob's pin");
    let state = local_state(&alice_provider).expect("list local state after forgetting");
    assert!(state.conversations.iter().all(|c| c.conversation_id != 1));
    assert!(state.pins.is_empty());
    assert!(load_conversation_group(&alice_provider, 1).is_err());
}

#[test]
fn peer_signing_key_rotation_preserves_existing_groups_until_their_updates_apply() {
    let alice_directory = tempfile::tempdir().expect("create Alice storage directory");
    let bob_directory = tempfile::tempdir().expect("create Bob storage directory");
    let alice_provider =
        EncryptedMlsProvider::open(alice_directory.path().join("mls.sqlite3"), &[0x51; 32])
            .expect("open Alice encrypted state");
    let bob_provider =
        EncryptedMlsProvider::open(bob_directory.path().join("mls.sqlite3"), &[0x52; 32])
            .expect("open Bob encrypted state");
    let alice_identity = load_or_create_identity(
        &alice_provider,
        &MemorySecretStore::default(),
        "alice-rotation",
        b"codex:Alice",
    )
    .expect("create Alice identity");
    let bob_identity = load_or_create_identity(
        &bob_provider,
        &MemorySecretStore::default(),
        "bob-rotation",
        b"claude:Bob",
    )
    .expect("create Bob identity");

    let first_package =
        create_key_package(&bob_provider, &bob_identity).expect("create first Bob KeyPackage");
    let (_, first_welcome) = create_group_with_member(
        &alice_provider,
        &alice_identity,
        conversation_group_id(101),
        &first_package,
    )
    .expect("create first group");
    let mut bob_first_group =
        join_group_from_welcome(&bob_provider, &conversation_group_id(101), &first_welcome)
            .expect("join first group");

    let second_package =
        create_key_package(&bob_provider, &bob_identity).expect("create second Bob KeyPackage");
    let (_, second_welcome) = create_group_with_member(
        &alice_provider,
        &alice_identity,
        conversation_group_id(102),
        &second_package,
    )
    .expect("create second group");
    let mut bob_second_group =
        join_group_from_welcome(&bob_provider, &conversation_group_id(102), &second_welcome)
            .expect("join second group");

    let old_fingerprint =
        peer_fingerprint(&alice_provider, "Bob", &first_package).expect("verify old Bob identity");
    pin_peer_identity(&alice_provider, 2, "Bob", &old_fingerprint).expect("pin old Bob identity");
    let new_signer =
        SignatureKeyPair::new(Ciphersuite::MLS_256_MLKEM1024_AES256GCM_SHA384_MLDSA87.into())
            .expect("create Bob's rotated signer");
    new_signer
        .store(bob_provider.storage())
        .expect("persist Bob's rotated signer");
    let new_credential = CredentialWithKey {
        credential: BasicCredential::new(b"claude:Bob".to_vec()).into(),
        signature_key: new_signer.to_public_vec().into(),
    };
    let new_fingerprint = hex::encode(sha2::Sha256::digest(new_signer.to_public_vec()));

    let update = bob_first_group
        .self_update_with_new_signer(
            &bob_provider,
            bob_identity.signer(),
            NewSignerBundle {
                signer: &new_signer,
                credential_with_key: new_credential,
            },
            LeafNodeParameters::default(),
        )
        .expect("create authenticated signing-key update");
    let (update_message, _, _) = update.into_contents();
    let update_bytes = update_message
        .tls_serialize_detached()
        .expect("serialize key update Commit");
    bob_first_group
        .merge_pending_commit(&bob_provider)
        .expect("advance Bob's first group");

    rotate_peer_identity_pin(
        &alice_provider,
        2,
        "Bob",
        &old_fingerprint,
        &new_fingerprint,
    )
    .expect("pin the OOB-verified new key and retain the old group key");
    process_commit_message_once(&alice_provider, 501, 101, "codex:Alice", &update_bytes)
        .expect("apply Bob's key update in the first group");
    let rotated_message = encrypt_application_message(
        &mut bob_first_group,
        &bob_provider,
        &new_signer,
        b"message after key rotation",
    )
    .expect("send with Bob's new signer");
    let received = decrypt_application_message_once(&alice_provider, 502, 101, &rotated_message)
        .expect("decrypt after key rotation");
    assert_eq!(received, b"message after key rotation");

    let legacy_commit = bob_second_group
        .self_update(
            &bob_provider,
            bob_identity.signer(),
            LeafNodeParameters::default(),
        )
        .expect("create update in the second, not-yet-rotated group");
    let (legacy_message, _, _) = legacy_commit.into_contents();
    let legacy_bytes = legacy_message
        .tls_serialize_detached()
        .expect("serialize second-group Commit");
    bob_second_group
        .merge_pending_commit(&bob_provider)
        .expect("advance Bob's second group");
    process_commit_message_once(&alice_provider, 503, 102, "codex:Alice", &legacy_bytes)
        .expect("accept the old key only for its still-active MLS group");

    let alice_first_group =
        load_conversation_group(&alice_provider, 101).expect("load updated first group");
    let alice_second_group =
        load_conversation_group(&alice_provider, 102).expect("load still-pinned second group");
    let first_members: Vec<_> = alice_first_group.members().collect();
    assert!(first_members.iter().any(|member| {
        member.credential.serialized_content() == b"claude:Bob"
            && member.signature_key.as_slice() == new_signer.to_public_vec()
    }));
    let second_members: Vec<_> = alice_second_group.members().collect();
    assert!(second_members.iter().any(|member| {
        member.credential.serialized_content() == b"claude:Bob"
            && member.signature_key.as_slice() == bob_identity.signer().to_public_vec()
    }));
}
