// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Persistent Signal group sender-key records.

use libsignal_protocol::{ProtocolAddress, SenderKeyRecord, SenderKeyStore, SignalProtocolError};
use uuid::Uuid;

use super::identity::peer_address_key;
use super::{SqlCipherSignalStore, load_state, save_state};

type ProtocolResult<T> = std::result::Result<T, SignalProtocolError>;

#[async_trait::async_trait(?Send)]
impl SenderKeyStore for SqlCipherSignalStore {
    async fn store_sender_key(
        &mut self,
        sender: &ProtocolAddress,
        distribution_id: Uuid,
        record: &SenderKeyRecord,
    ) -> ProtocolResult<()> {
        persist_sender_key(self, sender, distribution_id, record)
    }

    async fn load_sender_key(
        &mut self,
        sender: &ProtocolAddress,
        distribution_id: Uuid,
    ) -> ProtocolResult<Option<SenderKeyRecord>> {
        load_sender_key(self, sender, distribution_id)
    }
}

/// Stores a sender-key chain under its sender device and distribution UUID.
fn persist_sender_key(
    store: &SqlCipherSignalStore,
    sender: &ProtocolAddress,
    id: Uuid,
    record: &SenderKeyRecord,
) -> ProtocolResult<()> {
    let bytes = record.serialize()?;
    save_state(&store.connection, &sender_key_state(id, sender), &bytes)
        .map_err(super::protocol_storage_error("save sender key"))
}

/// Loads a sender-key chain without exposing its secret material to the relay.
fn load_sender_key(
    store: &SqlCipherSignalStore,
    sender: &ProtocolAddress,
    id: Uuid,
) -> ProtocolResult<Option<SenderKeyRecord>> {
    let bytes = load_state(&store.connection, &sender_key_state(id, sender))
        .map_err(super::protocol_storage_error("load sender key"))?;
    bytes
        .map(|record| SenderKeyRecord::deserialize(&record))
        .transpose()
}

/// Names the sender-key record by both protocol address and distribution identity.
fn sender_key_state(id: Uuid, sender: &ProtocolAddress) -> String {
    format!("sender_key:{}:{id}", peer_address_key(sender))
}
