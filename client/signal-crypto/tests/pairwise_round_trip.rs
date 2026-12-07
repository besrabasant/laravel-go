// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Verifies encrypted pairwise Signal messages survive wire transfer and process restart.

mod support;

use agent_relay_signal_crypto::{SignalOutboundMessage, SqlCipherSignalStore};
use libsignal_protocol::CiphertextMessage;
use support::pairwise_clients::SignalPair;
use support::pairwise_messages::{decrypt_wire_message, encrypt_wire_message};

/// Exercises an encrypted request/reply after both ratchet databases have been reopened.
#[test]
fn signal_pairwise_message_round_trips_after_restart() {
    futures::executor::block_on(verify_round_trip_after_restart());
}

/// Verifies both sides can exchange encrypted messages after restoring persisted sessions.
async fn verify_round_trip_after_restart() {
    let mut pair = SignalPair::create_signal_pair().await;
    pair.establish_alice_session().await;
    verify_alice_message(&pair).await;
    pair.reopen_clients();
    verify_bob_reply(&pair).await;
}

/// Sends Alice's encrypted message and confirms Bob receives its exact plaintext.
async fn verify_alice_message(pair: &SignalPair) {
    let message = encrypt_wire_message(
        &pair.alice,
        &pair.addresses.1,
        &pair.addresses.0,
        b"relay signal adapter smoke",
        create_outbox_entry("alice-request", 202),
    )
    .await;
    assert_outbox_matches_message(&pair.alice, "alice-request", &message);
    let plaintext =
        decrypt_wire_message(&pair.bob, &pair.addresses.0, &pair.addresses.1, &message).await;
    assert_eq!(plaintext, b"relay signal adapter smoke");
}

/// Sends Bob's encrypted reply after restart and confirms Alice restores the ratchet state.
async fn verify_bob_reply(pair: &SignalPair) {
    let message = encrypt_wire_message(
        &pair.bob,
        &pair.addresses.0,
        &pair.addresses.1,
        b"signal adapter reply",
        create_outbox_entry("bob-reply", 101),
    )
    .await;
    assert_outbox_matches_message(&pair.bob, "bob-reply", &message);
    let plaintext =
        decrypt_wire_message(&pair.alice, &pair.addresses.1, &pair.addresses.0, &message).await;
    assert_eq!(plaintext, b"signal adapter reply");
}

/// Creates a targeted delivery record whose ciphertext will be filled by the encryption step.
fn create_outbox_entry(key: &str, recipient_agent_id: i64) -> SignalOutboundMessage {
    SignalOutboundMessage {
        idempotency_key: key.into(),
        conversation_id: 7,
        recipient_agent_id,
        ciphertext: Vec::new(),
    }
}

/// Confirms the durable outbox contains the exact bytes returned for network submission.
fn assert_outbox_matches_message(
    store: &SqlCipherSignalStore,
    key: &str,
    message: &CiphertextMessage,
) {
    let pending = store
        .pending_signal_outbox()
        .expect("load pending ciphertext");
    let saved = pending
        .iter()
        .find(|entry| entry.idempotency_key == key)
        .expect("find matching outbox entry");
    assert_eq!(saved.ciphertext, message.serialize().to_vec());
}
