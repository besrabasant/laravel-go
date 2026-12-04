use agent_relay_crypto::{
    EncryptedMlsProvider, SecretStore, add_member_to_group, conversation_group_id,
    create_group_member_removal, create_group_with_member, create_key_package,
    decrypt_application_message, decrypt_application_message_once, encrypt_application_message,
    join_group_from_welcome, load_conversation_group, load_or_create_identity,
    process_commit_message,
};
use openmls::prelude::*;
use openmls_basic_credential::SignatureKeyPair;
use std::{collections::HashMap, sync::Mutex};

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
    let wire = encrypt_application_message(
        &mut alice_group,
        &alice_provider,
        alice_identity.signer(),
        plaintext,
    )
    .expect("encrypt message");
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
}
