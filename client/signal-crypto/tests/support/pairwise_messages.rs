// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Applies Signal ratchet operations transactionally and serializes messages through wire bytes.

use agent_relay_signal_crypto::{SignalOutboundMessage, SqlCipherSignalStore};
use libsignal_protocol::{
    CiphertextMessage, CiphertextMessageType, PreKeySignalMessage, ProtocolAddress, SignalMessage,
    message_decrypt, message_encrypt,
};
use rand::TryRngCore as _;
use std::time::SystemTime;

/// Holds the receiver's independently cloned libsignal storage trait views.
struct ReceiveStores {
    /// Mutable Double Ratchet session state.
    sessions: SqlCipherSignalStore,
    /// Mutable remote identity cache constrained by the persistent pin.
    identities: SqlCipherSignalStore,
    /// Mutable one-time prekeys that may be consumed during decrypt.
    prekeys: SqlCipherSignalStore,
    /// Read-only signed prekeys used to verify an initial message.
    signed_prekeys: SqlCipherSignalStore,
    /// Mutable post-quantum prekeys used during initial session setup.
    kyber_prekeys: SqlCipherSignalStore,
}

/// Encrypts, durably queues, and returns the exact wire-equivalent Signal message.
pub async fn encrypt_wire_message(
    store: &SqlCipherSignalStore,
    remote: &ProtocolAddress,
    local: &ProtocolAddress,
    plaintext: &[u8],
    mut outbox: SignalOutboundMessage,
) -> CiphertextMessage {
    let transaction = store
        .begin_signal_transaction()
        .expect("begin send transaction");
    let message = encrypt_with_stores(store, remote, local, plaintext).await;
    outbox.ciphertext = message.serialize().to_vec();
    transaction
        .queue_signal_outbound(&outbox)
        .expect("persist exact ciphertext");
    transaction.commit().expect("persist sending ratchet state");
    parse_wire_message(&message)
}

/// Applies Signal's encryption operation using cloned views over the same local database.
async fn encrypt_with_stores(
    store: &SqlCipherSignalStore,
    remote: &ProtocolAddress,
    local: &ProtocolAddress,
    plaintext: &[u8],
) -> CiphertextMessage {
    let mut sessions = store.clone();
    let mut identities = store.clone();
    message_encrypt(
        plaintext,
        remote,
        local,
        &mut sessions,
        &mut identities,
        SystemTime::now(),
        &mut rand::rngs::OsRng.unwrap_err(),
    )
    .await
    .expect("encrypt Signal message")
}

/// Reconstructs a concrete Signal message from its serialized wire representation.
fn parse_wire_message(message: &CiphertextMessage) -> CiphertextMessage {
    match message.message_type() {
        CiphertextMessageType::PreKey => CiphertextMessage::PreKeySignalMessage(
            PreKeySignalMessage::try_from(message.serialize()).expect("parse prekey wire message"),
        ),
        CiphertextMessageType::Whisper => CiphertextMessage::SignalMessage(
            SignalMessage::try_from(message.serialize()).expect("parse ratchet wire message"),
        ),
        other => panic!("unsupported Signal message type: {other:?}"),
    }
}

/// Decrypts a wire-equivalent message and commits ratchet advancement only after success.
pub async fn decrypt_wire_message(
    store: &SqlCipherSignalStore,
    remote: &ProtocolAddress,
    local: &ProtocolAddress,
    message: &CiphertextMessage,
) -> Vec<u8> {
    let transaction = store
        .begin_signal_transaction()
        .expect("begin receive transaction");
    let plaintext = decrypt_with_stores(store, remote, local, message).await;
    transaction
        .commit()
        .expect("persist receiving ratchet state");
    plaintext
}

/// Applies Signal decryption to receiver-local session, identity, and prekey stores.
async fn decrypt_with_stores(
    store: &SqlCipherSignalStore,
    remote: &ProtocolAddress,
    local: &ProtocolAddress,
    message: &CiphertextMessage,
) -> Vec<u8> {
    let mut stores = create_receive_stores(store);
    apply_message_decryption(message, remote, local, &mut stores).await
}

/// Applies the protocol decrypt operation using the receiver's independently persisted stores.
async fn apply_message_decryption(
    message: &CiphertextMessage,
    remote: &ProtocolAddress,
    local: &ProtocolAddress,
    stores: &mut ReceiveStores,
) -> Vec<u8> {
    message_decrypt(
        message,
        remote,
        local,
        &mut stores.sessions,
        &mut stores.identities,
        &mut stores.prekeys,
        &stores.signed_prekeys,
        &mut stores.kyber_prekeys,
        &mut rand::rngs::OsRng.unwrap_err(),
    )
    .await
    .expect("decrypt Signal message")
}

/// Creates independent trait views over one receiver database connection.
fn create_receive_stores(store: &SqlCipherSignalStore) -> ReceiveStores {
    ReceiveStores {
        sessions: store.clone(),
        identities: store.clone(),
        prekeys: store.clone(),
        signed_prekeys: store.clone(),
        kyber_prekeys: store.clone(),
    }
}
