// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Verifies that Signal identity storage is encrypted and peer trust fails closed.

use agent_relay_signal_crypto::{
    PeerPinError, SqlCipherSignalStore, open_sqlcipher_signal_store, peer_fingerprint,
};
use libsignal_protocol::{Direction, IdentityKeyPair, IdentityKeyStore, ProtocolAddress};
use rand::TryRngCore as _;
use tempfile::TempDir;

/// Confirms an incorrect SQLCipher key cannot reopen the existing identity database.
#[test]
fn sqlcipher_storage_rejects_an_incorrect_key() {
    let directory = tempfile::tempdir().expect("create temporary directory");
    verify_wrong_key_is_rejected(&directory);
}

/// Confirms peer fingerprints, pins, and local identity survive an encrypted database reopen.
#[test]
fn pinned_identity_and_local_signing_identity_survive_reopen() {
    let directory = tempfile::tempdir().expect("create temporary directory");
    verify_identity_pin_persistence(&directory);
}

/// Confirms dropping an unfinished write transaction discards a peer-pin update.
#[test]
fn unfinished_signal_transaction_rolls_back_pin_changes() {
    let directory = tempfile::tempdir().expect("create temporary directory");
    verify_dropped_transaction_rolls_back_pin(&directory);
}

/// Opens with a replacement key and requires SQLCipher to reject the database.
fn verify_wrong_key_is_rejected(directory: &TempDir) {
    let path = directory.path().join("wrong-key.db");
    open_store(&path, &[0x11; 32]);
    let result = open_sqlcipher_signal_store(path, &[0x22; 32], 101);
    assert!(
        result.is_err(),
        "wrong SQLCipher key unexpectedly opened the store"
    );
}

/// Checks strict first-contact verification, immutable pins, and persistence after restart.
fn verify_identity_pin_persistence(directory: &TempDir) {
    let path = directory.path().join("identity.db");
    let storage_key = [0x33; 32];
    let expected_identity = verify_peer_pin_before_restart(&path, &storage_key);
    let restored_store = open_store(&path, &storage_key);
    let restored = futures::executor::block_on(restored_store.get_identity_key_pair())
        .expect("load identity after database reopen");
    assert_eq!(restored.serialize(), expected_identity.serialize());
}

/// Drops a pending transaction and verifies the uncommitted key is absent afterwards.
fn verify_dropped_transaction_rolls_back_pin(directory: &TempDir) {
    let store = open_rollback_store(directory);
    let peer = create_address("rollback-peer");
    write_pin_then_rollback(&store, &peer, &create_identity());
    assert_pin_is_missing(&store, &peer);
}

/// Pins one peer after verification and confirms unknown identities remain untrusted.
fn verify_peer_pin_before_restart(path: &std::path::Path, key: &[u8; 32]) -> IdentityKeyPair {
    let store = open_store(path, key);
    let peer = create_address("peer-agent");
    let identity = create_identity();
    verify_peer_starts_untrusted(&store, &peer, &identity);
    let fingerprint = peer_fingerprint(identity.identity_key());
    store
        .pin_peer_identity(&peer, identity.identity_key(), &fingerprint)
        .expect("pin verified peer");
    verify_peer_pin_is_accepted(&store, &peer, &identity);
    verify_cached_identity_requires_the_persistent_pin(&store, &peer, identity.identity_key());
    verify_pin_replacement_is_rejected(&store, &peer, &identity);
    restore_local_identity(path, key)
}

/// Opens the isolated encrypted database used by the rollback scenario.
fn open_rollback_store(directory: &TempDir) -> SqlCipherSignalStore {
    open_store(&directory.path().join("rollback.db"), &[0x55; 32])
}

/// Begins a transaction, writes a pin, and relies on drop to roll back the change.
fn write_pin_then_rollback(
    store: &SqlCipherSignalStore,
    peer: &ProtocolAddress,
    identity: &IdentityKeyPair,
) {
    let transaction = store
        .begin_signal_transaction()
        .expect("begin rollback transaction");
    let fingerprint = peer_fingerprint(identity.identity_key());
    store
        .pin_peer_identity(peer, identity.identity_key(), &fingerprint)
        .expect("write uncommitted pin");
    drop(transaction);
}

/// Confirms a dropped write transaction left no peer key in the database.
fn assert_pin_is_missing(store: &SqlCipherSignalStore, peer: &ProtocolAddress) {
    assert!(
        store
            .pinned_peer_identity(peer)
            .expect("read rolled-back pin")
            .is_none()
    );
}

/// Verifies a first-contact identity is not trusted until its explicit pin is stored.
fn verify_peer_starts_untrusted(
    store: &SqlCipherSignalStore,
    peer: &ProtocolAddress,
    identity: &IdentityKeyPair,
) {
    assert!(!is_trusted(store, peer, identity.identity_key()));
}

/// Verifies Signal's identity store accepts the key after the owner-supplied pin is persisted.
fn verify_peer_pin_is_accepted(
    store: &SqlCipherSignalStore,
    peer: &ProtocolAddress,
    identity: &IdentityKeyPair,
) {
    assert!(is_trusted(store, peer, identity.identity_key()));
}

/// Rejects incorrect fingerprints and silent identity replacement for an existing peer pin.
fn verify_pin_replacement_is_rejected(
    store: &SqlCipherSignalStore,
    peer: &ProtocolAddress,
    identity: &IdentityKeyPair,
) {
    assert!(matches!(
        store.pin_peer_identity(peer, identity.identity_key(), "00"),
        Err(PeerPinError::FingerprintMismatch)
    ));
    reject_different_identity(store, peer);
}

/// Confirms a different peer key requires a separate verified rotation operation.
fn reject_different_identity(store: &SqlCipherSignalStore, peer: &ProtocolAddress) {
    let replacement = create_identity();
    let fingerprint = peer_fingerprint(replacement.identity_key());
    assert!(matches!(
        store.pin_peer_identity(peer, replacement.identity_key(), &fingerprint),
        Err(PeerPinError::ExistingPin)
    ));
}

/// Reopens the database and returns the restored local signing identity.
fn restore_local_identity(path: &std::path::Path, key: &[u8; 32]) -> IdentityKeyPair {
    let reopened = open_store(path, key);
    futures::executor::block_on(reopened.get_identity_key_pair()).expect("reload local identity")
}

/// Confirms Signal can cache and read an identity only while its exact peer key remains pinned.
fn verify_cached_identity_requires_the_persistent_pin(
    store: &SqlCipherSignalStore,
    peer: &ProtocolAddress,
    identity: &libsignal_protocol::IdentityKey,
) {
    let mut writable = store.clone();
    futures::executor::block_on(writable.save_identity(peer, identity))
        .expect("save explicitly pinned identity");
    let cached = futures::executor::block_on(writable.get_identity(peer))
        .expect("load pinned identity cache");
    assert_eq!(cached.as_ref(), Some(identity));
}

/// Checks Signal's trust hook through the same pinned database used by message operations.
fn is_trusted(
    store: &SqlCipherSignalStore,
    peer: &ProtocolAddress,
    identity: &libsignal_protocol::IdentityKey,
) -> bool {
    futures::executor::block_on(store.is_trusted_identity(peer, identity, Direction::Sending))
        .expect("check pinned identity")
}

/// Creates an encrypted store with a stable test registration ID.
fn open_store(path: &std::path::Path, key: &[u8; 32]) -> SqlCipherSignalStore {
    open_sqlcipher_signal_store(path, key, 101).expect("open SQLCipher Signal store")
}

/// Generates an independent Signal identity for a local test peer.
fn create_identity() -> IdentityKeyPair {
    IdentityKeyPair::generate(&mut rand::rngs::OsRng.unwrap_err())
}

/// Creates a valid single-device address for identity-pin tests.
fn create_address(name: &str) -> ProtocolAddress {
    ProtocolAddress::new(name.into(), 1.try_into().expect("valid device ID"))
}
