use agent_relay_crypto::{
    EncryptedMlsProvider, PQ_CIPHERSUITE, SecretStore, complete_agent_identity_rotation,
    create_group_invitation, create_group_invitation_once, create_key_package,
    decrypt_application_message, encrypt_application_message, identity_fingerprint,
    join_group_from_welcome_once, load_conversation_group, load_or_create_identity,
    peer_fingerprint, pending_group_invitations, pin_peer_identity, pinned_peer_identity,
    prepare_group_invitation, process_commit_message_once, rotate_agent_identity,
    rotate_peer_identity_pin,
};
use openmls_basic_credential::SignatureKeyPair;
use openmls_traits::OpenMlsProvider;
use rusqlite::Connection;
use std::{collections::HashMap, sync::Mutex};

#[derive(Default)]
struct MemorySecretStore(Mutex<HashMap<String, Vec<u8>>>);

#[test]
fn lifecycle_outbox_upgrade_preserves_rows_and_accepts_identity_commits() {
    let directory = tempfile::tempdir().expect("create temporary directory");
    let path = directory.path().join("mls.sqlite3");
    let key = [0x47; 32];
    {
        let connection = Connection::open(&path).expect("create old encrypted database");
        connection
            .execute_batch(&format!(
                "PRAGMA key = \"x'{}'\";
                CREATE TABLE agent_relay_lifecycle_outbox (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    conversation_id INTEGER NOT NULL,
                    target_agent_id INTEGER NOT NULL,
                    kind INTEGER NOT NULL CHECK (kind IN (1, 2, 3)),
                    payload BLOB NOT NULL
                );
                INSERT INTO agent_relay_lifecycle_outbox (id, conversation_id, target_agent_id, kind, payload)
                VALUES (7, 42, 9, 2, x'0102');",
                hex::encode(key)
            ))
            .expect("write pre-upgrade outbox row");
    }

    let provider =
        EncryptedMlsProvider::open(&path, &key).expect("upgrade lifecycle outbox schema");
    let pending = provider
        .pending_lifecycle_outbox()
        .expect("read migrated lifecycle outbox");
    assert_eq!(pending.len(), 1);
    assert_eq!(pending[0].id, 7);
    assert_eq!(pending[0].kind, "commit");
    drop(provider);

    {
        let connection = Connection::open(&path).expect("reopen upgraded database");
        connection
            .execute_batch(&format!(
                "PRAGMA key = \"x'{}'\";
                INSERT INTO agent_relay_lifecycle_outbox (conversation_id, target_agent_id, kind, payload)
                VALUES (42, 9, 4, x'0304');",
                hex::encode(key)
            ))
            .expect("write identity Commit to upgraded outbox");
    }

    let provider = EncryptedMlsProvider::open(&path, &key).expect("reopen migrated database");
    let pending = provider
        .pending_lifecycle_outbox()
        .expect("read identity Commit from migrated outbox");
    assert_eq!(pending.len(), 2);
    assert_eq!(pending[1].kind, "identity_commit");
}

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

#[test]
fn own_identity_rotation_updates_indexed_groups_and_persists_commit_delivery() {
    let alice_directory = tempfile::tempdir().expect("create Alice state");
    let bob_directory = tempfile::tempdir().expect("create Bob state");
    let alice_path = alice_directory.path().join("mls.sqlite3");
    let alice_store = MemorySecretStore::default();
    let bob_store = MemorySecretStore::default();
    let alice_provider =
        EncryptedMlsProvider::open(&alice_path, &[0x51; 32]).expect("open Alice state");
    let bob_provider =
        EncryptedMlsProvider::open(bob_directory.path().join("mls.sqlite3"), &[0x52; 32])
            .expect("open Bob state");
    let alice_identity = load_or_create_identity(
        &alice_provider,
        &alice_store,
        "alice-rotation",
        b"codex:Alice",
    )
    .expect("create Alice identity");
    let old_public_key = alice_identity.signer().to_public_vec();
    let bob_identity =
        load_or_create_identity(&bob_provider, &bob_store, "bob-rotation", b"claude:Bob")
            .expect("create Bob identity");
    let bob_package =
        create_key_package(&bob_provider, &bob_identity).expect("create Bob KeyPackage");
    let bob_fingerprint =
        peer_fingerprint(&alice_provider, "Bob", &bob_package).expect("verify Bob KeyPackage");
    pin_peer_identity(&alice_provider, 2, "Bob", &bob_fingerprint).expect("pin Bob");
    let operation =
        prepare_group_invitation(&alice_provider, 501, 2).expect("persist invitation intent");
    create_group_invitation_once(
        &alice_provider,
        &alice_identity,
        501,
        2,
        &operation.request_id,
        Some("Bob"),
        &bob_package,
    )
    .expect("create indexed MLS group");
    let welcome = alice_provider
        .pending_lifecycle_outbox()
        .expect("read welcome outbox")
        .into_iter()
        .find(|entry| entry.kind == "welcome")
        .expect("queued Welcome");
    let welcome = hex::decode(welcome.payload_hex).expect("decode Welcome");
    let alice_package =
        create_key_package(&alice_provider, &alice_identity).expect("create Alice KeyPackage");
    let alice_fingerprint =
        peer_fingerprint(&bob_provider, "Alice", &alice_package).expect("verify Alice KeyPackage");
    pin_peer_identity(&bob_provider, 1, "Alice", &alice_fingerprint).expect("pin Alice");
    join_group_from_welcome_once(&bob_provider, 701, 501, "claude:Bob", &welcome)
        .expect("join indexed group");
    for entry in alice_provider
        .pending_lifecycle_outbox()
        .expect("read initial lifecycle messages")
    {
        alice_provider
            .acknowledge_lifecycle_outbox(entry.id)
            .expect("record delivery before rotation");
    }

    let rotation = rotate_agent_identity(
        &alice_provider,
        &alice_store,
        "alice-rotation",
        b"codex:Alice",
    )
    .expect("rotate Alice identity");
    assert!(!rotation.resumed);
    assert_eq!(rotation.updated_groups, 1);
    assert_ne!(rotation.fingerprint, alice_fingerprint);
    let resumed = rotate_agent_identity(
        &alice_provider,
        &alice_store,
        "alice-rotation",
        b"codex:Alice",
    )
    .expect("resume durable rotation");
    assert!(resumed.resumed);
    assert_eq!(resumed.rotation_id, rotation.rotation_id);

    let commit = alice_provider
        .pending_lifecycle_outbox()
        .expect("read rotation Commit")
        .into_iter()
        .find(|entry| entry.kind == "identity_commit")
        .expect("queued rotation Commit");
    let commit = hex::decode(commit.payload_hex).expect("decode rotation Commit");
    let new_alice = load_or_create_identity(
        &alice_provider,
        &alice_store,
        "alice-rotation",
        b"codex:Alice",
    )
    .expect("load rotated identity");
    rotate_peer_identity_pin(
        &bob_provider,
        1,
        "Alice",
        &alice_fingerprint,
        &rotation.fingerprint,
    )
    .expect("pin Alice rotation");
    process_commit_message_once(&bob_provider, 702, 501, "claude:Bob", &commit)
        .expect("apply rotated identity Commit");
    assert_eq!(identity_fingerprint(&new_alice), rotation.fingerprint);

    for entry in alice_provider
        .pending_lifecycle_outbox()
        .expect("read outbox before completion")
    {
        alice_provider
            .acknowledge_lifecycle_outbox(entry.id)
            .expect("record relay acceptance");
    }
    complete_agent_identity_rotation(&alice_provider, &rotation.rotation_id)
        .expect("retire old identity key");
    assert!(
        SignatureKeyPair::read(
            alice_provider.storage(),
            &old_public_key,
            PQ_CIPHERSUITE.signature_algorithm(),
        )
        .is_none()
    );
    assert!(load_conversation_group(&alice_provider, 501).is_ok());
}

#[test]
fn membership_changes_and_outbox_entries_commit_atomically_and_survive_reopen() {
    let alice_directory = tempfile::tempdir().expect("create Alice storage directory");
    let bob_directory = tempfile::tempdir().expect("create Bob storage directory");
    let carol_directory = tempfile::tempdir().expect("create Carol storage directory");
    let alice_path = alice_directory.path().join("mls.sqlite3");
    let alice_secrets = MemorySecretStore::default();
    let alice_provider =
        EncryptedMlsProvider::open(&alice_path, &[0x11; 32]).expect("open Alice encrypted state");
    let bob_provider =
        EncryptedMlsProvider::open(bob_directory.path().join("mls.sqlite3"), &[0x22; 32])
            .expect("open Bob encrypted state");
    let carol_provider =
        EncryptedMlsProvider::open(carol_directory.path().join("mls.sqlite3"), &[0x33; 32])
            .expect("open Carol encrypted state");
    let alice_identity =
        load_or_create_identity(&alice_provider, &alice_secrets, "alice", b"codex:Alice")
            .expect("create Alice identity");
    let bob_identity = load_or_create_identity(
        &bob_provider,
        &MemorySecretStore::default(),
        "bob",
        b"claude:Bob",
    )
    .expect("create Bob identity");
    let bob_key_package =
        create_key_package(&bob_provider, &bob_identity).expect("create Bob KeyPackage");
    let alice_key_package =
        create_key_package(&alice_provider, &alice_identity).expect("create Alice KeyPackage");

    create_group_invitation(&alice_provider, &alice_identity, 77, 2, &bob_key_package)
        .expect("create group and persist Welcome");
    assert!(
        pending_group_invitations(&alice_provider)
            .expect("read pending invitations")
            .is_empty()
    );
    let mut pending = alice_provider
        .pending_lifecycle_outbox()
        .expect("read local outbox");
    assert_eq!(pending.len(), 1);
    assert_eq!(pending[0].kind, "welcome");
    let welcome = hex::decode(&pending[0].payload_hex).expect("decode persisted Welcome");
    let alice_fingerprint = peer_fingerprint(&bob_provider, "Alice", &alice_key_package)
        .expect("verify Alice KeyPackage");
    let unverified = join_group_from_welcome_once(&bob_provider, 101, 77, "claude:Bob", &welcome)
        .expect_err("refuse an unpinned inviter");
    assert!(unverified.to_string().contains(&alice_fingerprint));
    pin_peer_identity(&bob_provider, 1, "Alice", &alice_fingerprint).expect("pin Alice identity");
    join_group_from_welcome_once(&bob_provider, 101, 77, "claude:Bob", &welcome)
        .expect("Bob joins from persisted Welcome");
    join_group_from_welcome_once(&bob_provider, 101, 77, "claude:Bob", &welcome)
        .expect("redelivered Welcome is idempotent");
    alice_provider
        .acknowledge_lifecycle_outbox(pending[0].id)
        .expect("ack delivered Welcome");

    let carol_identity = load_or_create_identity(
        &carol_provider,
        &MemorySecretStore::default(),
        "carol",
        b"antigravity:Carol",
    )
    .expect("create Carol identity");
    let carol_key_package =
        create_key_package(&carol_provider, &carol_identity).expect("create Carol KeyPackage");
    let alice_fingerprint = peer_fingerprint(&carol_provider, "Alice", &alice_key_package)
        .expect("verify Alice KeyPackage");
    let carol_fingerprint = peer_fingerprint(&bob_provider, "Carol", &carol_key_package)
        .expect("verify Carol KeyPackage");
    create_group_invitation(&alice_provider, &alice_identity, 77, 3, &carol_key_package)
        .expect("add Carol and persist Commit and Welcome");
    pending = alice_provider
        .pending_lifecycle_outbox()
        .expect("read membership outbox");
    assert_eq!(pending.len(), 2);
    assert_eq!(pending[0].kind, "commit");
    assert_eq!(pending[1].kind, "welcome");

    let commit = hex::decode(&pending[0].payload_hex).expect("decode persisted Commit");
    let unverified_commit =
        process_commit_message_once(&bob_provider, 202, 77, "claude:Bob", &commit)
            .expect_err("refuse a Commit introducing an unpinned member");
    assert!(unverified_commit.to_string().contains(&carol_fingerprint));
    pin_peer_identity(&bob_provider, 3, "Carol", &carol_fingerprint).expect("pin Carol identity");
    process_commit_message_once(&bob_provider, 202, 77, "claude:Bob", &commit)
        .expect("Bob applies persisted Commit");
    process_commit_message_once(&bob_provider, 202, 77, "claude:Bob", &commit)
        .expect("redelivered Commit is idempotent");
    let mut bob_group = load_conversation_group(&bob_provider, 77).expect("load Bob updated group");
    let welcome = hex::decode(&pending[1].payload_hex).expect("decode persisted Welcome");
    let bob_fingerprint =
        peer_fingerprint(&carol_provider, "Bob", &bob_key_package).expect("verify Bob KeyPackage");
    let unverified_welcome =
        join_group_from_welcome_once(&carol_provider, 303, 77, "antigravity:Carol", &welcome)
            .expect_err("refuse a Welcome with unpinned group members");
    assert!(!unverified_welcome.to_string().is_empty());
    pin_peer_identity(&carol_provider, 2, "Bob", &bob_fingerprint).expect("pin Bob identity");
    pin_peer_identity(&carol_provider, 1, "Alice", &alice_fingerprint).expect("pin Alice identity");
    join_group_from_welcome_once(&carol_provider, 303, 77, "antigravity:Carol", &welcome)
        .expect("Carol joins the updated group");
    join_group_from_welcome_once(&carol_provider, 303, 77, "antigravity:Carol", &welcome)
        .expect("redelivered Welcome is idempotent");
    let mut carol_group =
        load_conversation_group(&carol_provider, 77).expect("load Carol group after Welcome");

    let ciphertext = encrypt_application_message(
        &mut load_conversation_group(&alice_provider, 77).expect("load Alice group"),
        &alice_provider,
        alice_identity.signer(),
        b"outbox survived group update",
    )
    .expect("encrypt with updated group");
    assert_eq!(
        decrypt_application_message(&mut bob_group, &bob_provider, &ciphertext)
            .expect("Bob decrypts after Commit"),
        b"outbox survived group update"
    );
    assert_eq!(
        decrypt_application_message(&mut carol_group, &carol_provider, &ciphertext)
            .expect("Carol decrypts after Welcome"),
        b"outbox survived group update"
    );

    let reopened =
        EncryptedMlsProvider::open(&alice_path, &[0x11; 32]).expect("reopen Alice encrypted state");
    assert_eq!(
        reopened
            .pending_lifecycle_outbox()
            .expect("read reopened outbox")
            .len(),
        2,
        "undelivered lifecycle entries must survive process restart"
    );
    for entry in pending {
        reopened
            .acknowledge_lifecycle_outbox(entry.id)
            .expect("ack lifecycle entry");
    }
    assert!(
        reopened
            .pending_lifecycle_outbox()
            .expect("verify cleared outbox")
            .is_empty()
    );
}

#[test]
fn failed_membership_change_rolls_back_group_state_and_outbox() {
    let directory = tempfile::tempdir().expect("create storage directory");
    let path = directory.path().join("mls.sqlite3");
    let provider = EncryptedMlsProvider::open(&path, &[0x44; 32]).expect("open encrypted state");
    let identity = load_or_create_identity(
        &provider,
        &MemorySecretStore::default(),
        "owner",
        b"codex:Owner",
    )
    .expect("create owner identity");

    let operation = prepare_group_invitation(&provider, 88, 9).expect("persist invite intent");
    assert!(
        create_group_invitation_once(
            &provider,
            &identity,
            88,
            9,
            &operation.request_id,
            None,
            b"invalid-key-package",
        )
        .is_err()
    );
    let reopened =
        EncryptedMlsProvider::open(&path, &[0x44; 32]).expect("reopen encrypted invitation state");
    let pending = pending_group_invitations(&reopened).expect("read recovered invite intent");
    assert_eq!(pending.len(), 1);
    assert_eq!(pending[0].request_id, operation.request_id);
    assert!(
        provider
            .pending_lifecycle_outbox()
            .expect("read outbox")
            .is_empty()
    );
    assert!(load_conversation_group(&provider, 88).is_err());
}

#[test]
fn invitations_reject_a_valid_key_package_with_the_wrong_agent_identity() {
    let owner_directory = tempfile::tempdir().expect("create owner storage directory");
    let recipient_directory = tempfile::tempdir().expect("create recipient storage directory");
    let owner_provider =
        EncryptedMlsProvider::open(owner_directory.path().join("mls.sqlite3"), &[0x66; 32])
            .expect("open owner encrypted state");
    let recipient_provider =
        EncryptedMlsProvider::open(recipient_directory.path().join("mls.sqlite3"), &[0x77; 32])
            .expect("open recipient encrypted state");
    let owner_identity = load_or_create_identity(
        &owner_provider,
        &MemorySecretStore::default(),
        "owner",
        b"codex:Owner",
    )
    .expect("create owner identity");
    let recipient_identity = load_or_create_identity(
        &recipient_provider,
        &MemorySecretStore::default(),
        "recipient",
        b"claude:Recipient",
    )
    .expect("create recipient identity");
    let key_package = create_key_package(&recipient_provider, &recipient_identity)
        .expect("create recipient KeyPackage");
    let operation =
        prepare_group_invitation(&owner_provider, 99, 7).expect("persist invitation intent");

    assert!(
        create_group_invitation_once(
            &owner_provider,
            &owner_identity,
            99,
            7,
            &operation.request_id,
            Some("Impostor"),
            &key_package,
        )
        .is_err()
    );
    let fingerprint = peer_fingerprint(&owner_provider, "Recipient", &key_package)
        .expect("verify and fingerprint recipient KeyPackage");
    let unverified = create_group_invitation_once(
        &owner_provider,
        &owner_identity,
        99,
        7,
        &operation.request_id,
        Some("Recipient"),
        &key_package,
    )
    .expect_err("refuse an unpinned peer");
    assert!(unverified.to_string().contains(&fingerprint));
    pin_peer_identity(&owner_provider, 7, "Recipient", &fingerprint)
        .expect("pin verified recipient identity");
    let initial_pin = pinned_peer_identity(&owner_provider, 7).expect("read current peer pin");
    assert_eq!(initial_pin.agent_name, "Recipient");
    assert_eq!(initial_pin.current_fingerprint, fingerprint);
    assert!(initial_pin.historical_fingerprints.is_empty());
    assert!(pin_peer_identity(&owner_provider, 7, "Recipient", &"00".repeat(32)).is_err());
    assert!(
        pin_peer_identity(&owner_provider, 7, "Recipient", &fingerprint.to_uppercase()).is_err()
    );
    assert!(
        create_group_invitation_once(
            &owner_provider,
            &owner_identity,
            99,
            7,
            &operation.request_id,
            Some("Recipient"),
            &key_package,
        )
        .expect("accept recipient's identity-matching KeyPackage")
    );
    let rotated_fingerprint = "11".repeat(32);
    rotate_peer_identity_pin(
        &owner_provider,
        7,
        "Recipient",
        &fingerprint,
        &rotated_fingerprint,
    )
    .expect("rotate the pin after out-of-band verification");
    let rotated_pin = pinned_peer_identity(&owner_provider, 7).expect("read rotated peer pin");
    assert_eq!(rotated_pin.current_fingerprint, rotated_fingerprint);
    assert_eq!(
        rotated_pin.historical_fingerprints,
        vec![fingerprint.clone()]
    );
    rotate_peer_identity_pin(
        &owner_provider,
        7,
        "Recipient",
        &fingerprint,
        &rotated_fingerprint,
    )
    .expect("retry pin rotation idempotently");
    assert!(
        rotate_peer_identity_pin(
            &owner_provider,
            7,
            "Recipient",
            &"22".repeat(32),
            &"33".repeat(32),
        )
        .is_err()
    );
    let next_operation =
        prepare_group_invitation(&owner_provider, 100, 7).expect("prepare next invitation");
    assert!(
        create_group_invitation_once(
            &owner_provider,
            &owner_identity,
            100,
            7,
            &next_operation.request_id,
            Some("Recipient"),
            &key_package,
        )
        .is_err()
    );
}
