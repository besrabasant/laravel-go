// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Creates pinned client identities and independent encrypted stores for pairwise tests.

use agent_relay_signal_crypto::{
    SqlCipherSignalStore, open_sqlcipher_signal_store, peer_fingerprint,
};
use libsignal_protocol::{IdentityKeyStore, ProtocolAddress};
use rand::TryRngCore as _;
use std::path::PathBuf;
use tempfile::TempDir;

use super::issue_prekey_bundle;

/// Owns two encrypted clients, database paths, and their protocol addresses.
pub struct SignalPair {
    /// Keeps the temporary database directory alive for the complete test.
    _directory: TempDir,
    /// Alice's persisted database path.
    pub alice_path: PathBuf,
    /// Bob's persisted database path.
    pub bob_path: PathBuf,
    /// Test-only storage key for both independent local stores.
    storage_key: [u8; 32],
    /// Alice's local encrypted Signal stores.
    pub alice: SqlCipherSignalStore,
    /// Bob's local encrypted Signal stores.
    pub bob: SqlCipherSignalStore,
    /// Alice and Bob addresses in sender/recipient order.
    pub addresses: (ProtocolAddress, ProtocolAddress),
}

impl SignalPair {
    /// Creates two isolated clients and simulates the owner's verified fingerprint input.
    pub async fn create_signal_pair() -> Self {
        let directory = tempfile::tempdir().expect("create encrypted test directory");
        Self::create_stores(directory).await
    }

    /// Opens both encrypted databases and records stable device addresses.
    async fn create_stores(directory: TempDir) -> Self {
        let paths = create_pair_database_paths(&directory);
        let mut pair = Self::open_clients(directory, paths);
        pair.pin_both_peer_identities().await;
        pair
    }

    /// Opens both local databases and constructs the addresses used by the pairwise protocol.
    fn open_clients(directory: TempDir, paths: PairDatabasePaths) -> Self {
        let storage_key = [0x42; 32];
        let alice = open_test_store(&paths.alice, &storage_key, 101);
        let bob = open_test_store(&paths.bob, &storage_key, 202);
        Self {
            _directory: directory,
            alice_path: paths.alice,
            bob_path: paths.bob,
            storage_key,
            alice,
            bob,
            addresses: create_addresses(),
        }
    }

    /// Pins both public identities using fingerprints computed from fixture-local identity keys.
    async fn pin_both_peer_identities(&mut self) {
        self.pin_bob_identity_for_alice().await;
        self.pin_alice_identity_for_bob().await;
    }

    /// Pins Bob before the fixture publishes his prekey bundle to Alice.
    async fn pin_bob_identity_for_alice(&self) {
        let identity = self
            .bob
            .get_identity_key_pair()
            .await
            .expect("load Bob identity");
        let fingerprint = peer_fingerprint(identity.identity_key());
        self.alice
            .pin_peer_identity(&self.addresses.1, identity.identity_key(), &fingerprint)
            .expect("pin verified Bob identity");
    }

    /// Pins Alice's identity at Bob before either side processes a message.
    async fn pin_alice_identity_for_bob(&self) {
        let identity = self
            .alice
            .get_identity_key_pair()
            .await
            .expect("load Alice identity");
        let fingerprint = peer_fingerprint(identity.identity_key());
        self.bob
            .pin_peer_identity(&self.addresses.0, identity.identity_key(), &fingerprint)
            .expect("pin verified Alice identity");
    }

    /// Establishes Alice's session only after Bob's prekeys have been committed to storage.
    pub async fn establish_alice_session(&mut self) {
        let bundle = issue_prekey_bundle(&mut self.bob).await;
        self.process_alice_bundle(&bundle).await;
    }

    /// Processes and commits Bob's bundle so later messages use a persisted ratchet.
    async fn process_alice_bundle(&mut self, bundle: &libsignal_protocol::PreKeyBundle) {
        let transaction = self
            .alice
            .begin_signal_transaction()
            .expect("begin session transaction");
        apply_prekey_bundle(self, bundle).await;
        transaction
            .commit()
            .expect("persist established ratchet session");
    }

    /// Reopens the clients to prove their SQLCipher records restore across process boundaries.
    pub fn reopen_clients(&mut self) {
        self.alice = open_test_store(&self.alice_path, &self.storage_key, 101);
        self.bob = open_test_store(&self.bob_path, &self.storage_key, 202);
    }
}

/// Names the two temporary databases before the local stores are opened.
struct PairDatabasePaths {
    alice: PathBuf,
    bob: PathBuf,
}

/// Creates distinct persistent database paths inside the pair's temporary directory.
fn create_pair_database_paths(directory: &TempDir) -> PairDatabasePaths {
    PairDatabasePaths {
        alice: directory.path().join("alice.db"),
        bob: directory.path().join("bob.db"),
    }
}

/// Applies a prekey bundle using independent trait views over Alice's shared database.
async fn apply_prekey_bundle(pair: &SignalPair, bundle: &libsignal_protocol::PreKeyBundle) {
    use libsignal_protocol::process_prekey_bundle;
    let (mut sessions, mut identities) = (pair.alice.clone(), pair.alice.clone());
    process_prekey_bundle(
        &pair.addresses.1,
        &pair.addresses.0,
        &mut sessions,
        &mut identities,
        bundle,
        std::time::SystemTime::now(),
        &mut rand::rngs::OsRng.unwrap_err(),
    )
    .await
    .expect("establish Signal session");
}

/// Opens one test client database with its independently supplied storage key.
fn open_test_store(path: &PathBuf, key: &[u8; 32], registration_id: u32) -> SqlCipherSignalStore {
    open_sqlcipher_signal_store(path, key, registration_id).expect("open encrypted Signal store")
}

/// Creates stable protocol addresses for the two fixture clients.
fn create_addresses() -> (ProtocolAddress, ProtocolAddress) {
    let alice = ProtocolAddress::new("Alice".into(), 1.try_into().expect("device ID"));
    let bob = ProtocolAddress::new("Bob".into(), 1.try_into().expect("device ID"));
    (alice, bob)
}
