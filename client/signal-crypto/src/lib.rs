// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Agent Relay's isolated adapter boundary for the Signal Protocol.
//!
//! This crate is separately licensed because it links Signal's AGPL-only
//! implementation. It must not expose plaintext or protocol state to the Go
//! relay. It currently provides SQLCipher-backed protocol storage, peer pins,
//! and pairwise message operations; relay bridge and durable delivery integration
//! remain pending.

mod credentials;
mod storage;

pub use credentials::{SignalSystemSecretStore, open_signal_store_with_system_credentials};
pub use storage::{
    PeerPinError, SignalOutboundMessage, SignalOutboxError, SignalStoreError,
    SignalStoreTransaction, SqlCipherSignalStore, open_signal_store_with_secret_store,
    open_sqlcipher_signal_store, peer_fingerprint,
};
