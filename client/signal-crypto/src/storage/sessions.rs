// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Persistent pairwise ratchet sessions keyed by the full Signal device address.

use super::identity::peer_address_key;
use super::{SqlCipherSignalStore, load_state, save_state};
use libsignal_protocol::{
    ProtocolAddress, ProtocolStore, SessionRecord, SessionStore, SignalProtocolError,
};

type ProtocolResult<T> = std::result::Result<T, SignalProtocolError>;

#[async_trait::async_trait(?Send)]
impl SessionStore for SqlCipherSignalStore {
    async fn load_session(
        &self,
        address: &ProtocolAddress,
    ) -> ProtocolResult<Option<SessionRecord>> {
        load_session_record(self, address)
    }

    async fn store_session(
        &mut self,
        address: &ProtocolAddress,
        record: &SessionRecord,
    ) -> ProtocolResult<()> {
        persist_session_record(self, address, record)
    }
}

/// Loads the active and archived ratchet sessions for a specific device address.
fn load_session_record(
    store: &SqlCipherSignalStore,
    address: &ProtocolAddress,
) -> ProtocolResult<Option<SessionRecord>> {
    let bytes = load_state(&store.connection, &session_key(address))
        .map_err(super::protocol_storage_error("load ratchet session"))?;
    bytes
        .map(|record| SessionRecord::deserialize(&record))
        .transpose()
}

/// Persists serialized Signal ratchet state inside the SQLCipher database.
fn persist_session_record(
    store: &SqlCipherSignalStore,
    address: &ProtocolAddress,
    record: &SessionRecord,
) -> ProtocolResult<()> {
    let bytes = record.serialize()?;
    save_state(&store.connection, &session_key(address), &bytes)
        .map_err(super::protocol_storage_error("save ratchet session"))
}

/// Separates ratchet records from identities, prekeys, and sender-key records.
fn session_key(address: &ProtocolAddress) -> String {
    format!("session:{}", peer_address_key(address))
}

/// Combines the first-party protocol store marker over all persistent protocol traits.
impl ProtocolStore for SqlCipherSignalStore {}
