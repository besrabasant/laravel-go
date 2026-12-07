// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Persistent one-time, signed, and Kyber prekey records.

use super::{SqlCipherSignalStore, load_state, remove_state, save_state};
use libsignal_protocol::{
    GenericSignedPreKey, KyberPreKeyId, KyberPreKeyRecord, KyberPreKeyStore, PreKeyId,
    PreKeyRecord, PreKeyStore, PublicKey, SignalProtocolError, SignedPreKeyId, SignedPreKeyRecord,
    SignedPreKeyStore,
};

type ProtocolResult<T> = std::result::Result<T, SignalProtocolError>;

#[async_trait::async_trait(?Send)]
impl PreKeyStore for SqlCipherSignalStore {
    async fn get_pre_key(&self, prekey_id: PreKeyId) -> ProtocolResult<PreKeyRecord> {
        load_record(
            self,
            &pre_key_key(prekey_id),
            PreKeyRecord::deserialize,
            SignalProtocolError::InvalidPreKeyId,
        )
    }

    async fn save_pre_key(
        &mut self,
        prekey_id: PreKeyId,
        record: &PreKeyRecord,
    ) -> ProtocolResult<()> {
        save_record(self, &pre_key_key(prekey_id), record.serialize())
    }

    async fn remove_pre_key(&mut self, prekey_id: PreKeyId) -> ProtocolResult<()> {
        remove_record(self, &pre_key_key(prekey_id))
    }
}

#[async_trait::async_trait(?Send)]
impl SignedPreKeyStore for SqlCipherSignalStore {
    async fn get_signed_pre_key(
        &self,
        prekey_id: SignedPreKeyId,
    ) -> ProtocolResult<SignedPreKeyRecord> {
        load_record(
            self,
            &signed_pre_key_key(prekey_id),
            SignedPreKeyRecord::deserialize,
            SignalProtocolError::InvalidSignedPreKeyId,
        )
    }

    async fn save_signed_pre_key(
        &mut self,
        prekey_id: SignedPreKeyId,
        record: &SignedPreKeyRecord,
    ) -> ProtocolResult<()> {
        save_record(self, &signed_pre_key_key(prekey_id), record.serialize())
    }
}

#[async_trait::async_trait(?Send)]
impl KyberPreKeyStore for SqlCipherSignalStore {
    async fn get_kyber_pre_key(
        &self,
        prekey_id: KyberPreKeyId,
    ) -> ProtocolResult<KyberPreKeyRecord> {
        load_record(
            self,
            &kyber_pre_key_key(prekey_id),
            KyberPreKeyRecord::deserialize,
            SignalProtocolError::InvalidKyberPreKeyId,
        )
    }

    async fn save_kyber_pre_key(
        &mut self,
        prekey_id: KyberPreKeyId,
        record: &KyberPreKeyRecord,
    ) -> ProtocolResult<()> {
        save_record(self, &kyber_pre_key_key(prekey_id), record.serialize())
    }

    async fn mark_kyber_pre_key_used(
        &mut self,
        prekey_id: KyberPreKeyId,
        ec_prekey_id: SignedPreKeyId,
        base_key: &PublicKey,
    ) -> ProtocolResult<()> {
        mark_kyber_prekey_use(self, prekey_id, ec_prekey_id, base_key)
    }
}

/// Loads and deserializes a prekey record from the encrypted key-value table.
fn load_record<T>(
    store: &SqlCipherSignalStore,
    key: &str,
    decode: impl FnOnce(&[u8]) -> ProtocolResult<T>,
    missing: SignalProtocolError,
) -> ProtocolResult<T> {
    let bytes = load_state(&store.connection, key)
        .map_err(super::protocol_storage_error("load prekey"))?
        .ok_or(missing)?;
    decode(&bytes)
}

/// Serializes and persists a Signal prekey without returning its secret bytes to callers.
fn save_record(
    store: &SqlCipherSignalStore,
    key: &str,
    encoded: ProtocolResult<Vec<u8>>,
) -> ProtocolResult<()> {
    let encoded = encoded?;
    save_state(&store.connection, key, &encoded)
        .map_err(super::protocol_storage_error("save prekey"))
}

/// Removes a consumed one-time prekey from encrypted storage.
fn remove_record(store: &SqlCipherSignalStore, key: &str) -> ProtocolResult<()> {
    remove_state(&store.connection, key).map_err(super::protocol_storage_error("remove prekey"))
}

/// Rejects a repeated Kyber prekey/base-key pair to prevent replayed key reuse.
fn mark_kyber_prekey_use(
    store: &SqlCipherSignalStore,
    id: KyberPreKeyId,
    ec_id: SignedPreKeyId,
    base: &PublicKey,
) -> ProtocolResult<()> {
    let key = format!("used_kyber:{id}:{ec_id}:{}", hex::encode(base.serialize()));
    let inserted = store
        .connection
        .execute(
            "INSERT OR IGNORE INTO signal_state (state_key, value) VALUES (?1, X'01')",
            [&key],
        )
        .map_err(super::protocol_storage_error("mark Kyber prekey used"))?;
    reject_replayed_kyber_use(inserted)
}

/// Fails closed when a last-resort Kyber key would be reused for the same handshake base key.
fn reject_replayed_kyber_use(inserted: usize) -> ProtocolResult<()> {
    if inserted == 0 {
        return Err(SignalProtocolError::InvalidArgument(
            "Kyber prekey reuse detected".into(),
        ));
    }
    Ok(())
}

/// Creates the encrypted state key for a one-time classical prekey.
fn pre_key_key(id: PreKeyId) -> String {
    format!("prekey:{id}")
}

/// Creates the encrypted state key for a signed classical prekey.
fn signed_pre_key_key(id: SignedPreKeyId) -> String {
    format!("signed_prekey:{id}")
}

/// Creates the encrypted state key for a signed post-quantum Kyber prekey.
fn kyber_pre_key_key(id: KyberPreKeyId) -> String {
    format!("kyber_prekey:{id}")
}
