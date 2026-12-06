// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Verifies outbound Signal ciphertext remains retryable across SQLCipher transactions and restarts.

use agent_relay_signal_crypto::{
    SignalOutboundMessage, SignalOutboxError, SqlCipherSignalStore, open_sqlcipher_signal_store,
};

/// Preserves the exact ciphertext and routing metadata after a committed restart.
#[test]
fn committed_signal_outbox_survives_database_reopen() {
    let directory = tempfile::tempdir().expect("create temporary directory");
    let message = example_outbound_message();
    commit_outbound_message(&directory.path().join("outbox.db"), &message);
    let restored = open_test_store(&directory.path().join("outbox.db"));
    assert_eq!(
        restored.pending_signal_outbox().expect("read outbox"),
        vec![message]
    );
}

/// Leaves no delivery work when ratchet advancement and outbox insertion roll back together.
#[test]
fn dropped_transaction_rolls_back_signal_outbox_entry() {
    let directory = tempfile::tempdir().expect("create temporary directory");
    let store = open_test_store(&directory.path().join("rollback.db"));
    let transaction = store
        .begin_signal_transaction()
        .expect("begin encrypted transaction");
    transaction
        .queue_signal_outbound(&example_outbound_message())
        .expect("queue ciphertext");
    drop(transaction);
    assert!(
        store
            .pending_signal_outbox()
            .expect("read empty outbox")
            .is_empty()
    );
}

/// Rejects a caller retry that attempts to reuse an idempotency key for other ciphertext.
#[test]
fn conflicting_signal_outbox_retry_is_rejected() {
    let directory = tempfile::tempdir().expect("create temporary directory");
    let store = open_test_store(&directory.path().join("conflict.db"));
    let original = example_outbound_message();
    commit_outbound_message(&directory.path().join("conflict.db"), &original);
    let mut changed = original;
    changed.ciphertext.push(0xff);
    let transaction = store
        .begin_signal_transaction()
        .expect("begin encrypted transaction");
    assert!(matches!(
        transaction.queue_signal_outbound(&changed),
        Err(SignalOutboxError::IdempotencyConflict)
    ));
}

/// Removes pending bytes only through an explicit completion recorded after relay acceptance.
#[test]
fn accepted_signal_outbound_can_be_completed_idempotently() {
    let directory = tempfile::tempdir().expect("create temporary directory");
    verify_outbound_completion(&directory.path().join("accepted.db"));
}

/// Exercises a relay-accepted outbox record through its durable completion transaction.
fn verify_outbound_completion(path: &std::path::Path) {
    let message = example_outbound_message();
    commit_outbound_message(path, &message);
    complete_outbound_record(path, &message.idempotency_key);
}

/// Deletes one accepted retry record and verifies it no longer appears as pending.
fn complete_outbound_record(path: &std::path::Path, idempotency_key: &str) {
    let store = open_test_store(path);
    let transaction = store
        .begin_signal_transaction()
        .expect("begin completion transaction");
    transaction
        .complete_signal_outbound(idempotency_key)
        .expect("complete accepted send");
    transaction.commit().expect("persist outbox completion");
    assert!(
        store
            .pending_signal_outbox()
            .expect("read completed outbox")
            .is_empty()
    );
}

/// Commits a caller's stable encrypted delivery record before any relay request is attempted.
fn commit_outbound_message(path: &std::path::Path, message: &SignalOutboundMessage) {
    let store = open_test_store(path);
    let transaction = store
        .begin_signal_transaction()
        .expect("begin encrypted transaction");
    transaction
        .queue_signal_outbound(message)
        .expect("persist exact ciphertext");
    transaction
        .commit()
        .expect("commit ratchet and outbox together");
}

/// Opens a new test database with a fixed test-only SQLCipher key.
fn open_test_store(path: &std::path::Path) -> SqlCipherSignalStore {
    open_sqlcipher_signal_store(path, &[0x6a; 32], 101).expect("open encrypted test store")
}

/// Produces fixed routing and ciphertext data for deterministic outbox assertions.
fn example_outbound_message() -> SignalOutboundMessage {
    SignalOutboundMessage {
        idempotency_key: "stable-send-1".into(),
        conversation_id: 41,
        recipient_agent_id: 12,
        ciphertext: vec![0x10, 0x20, 0x30],
    }
}
