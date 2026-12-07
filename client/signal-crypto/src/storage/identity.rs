// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Identity persistence and explicit peer-pin enforcement for Signal sessions.

use libsignal_protocol::{
    Direction, IdentityChange, IdentityKey, IdentityKeyPair, IdentityKeyStore, ProtocolAddress,
    SignalProtocolError,
};
use sha2::{Digest, Sha256};

use super::{SignalStoreError, SqlCipherSignalStore, load_identity, load_state, save_state};

type ProtocolResult<T> = std::result::Result<T, SignalProtocolError>;

/// Reports failed first-contact verification or a peer key change requiring explicit rotation.
#[derive(Debug, thiserror::Error)]
pub enum PeerPinError {
    /// The supplied peer identity does not match its independently verified fingerprint.
    #[error("peer identity does not match the verified fingerprint")]
    FingerprintMismatch,
    /// A different peer identity is already pinned and cannot be overwritten implicitly.
    #[error("peer identity is already pinned; use the explicit pin-rotation workflow")]
    ExistingPin,
    /// SQLCipher could not load or persist the peer identity record.
    #[error("peer identity pin storage failed: {0}")]
    Storage(#[from] rusqlite::Error),
    /// Persisted identity bytes were corrupt or could not be parsed.
    #[error("stored peer identity is invalid: {0}")]
    InvalidIdentity(String),
}

/// Returns the stable local database key for a Signal agent/device address.
pub fn peer_address_key(address: &ProtocolAddress) -> String {
    format!(
        "{}:{}:{}",
        address.name().len(),
        address.name(),
        u32::from(address.device_id())
    )
}

/// Returns the lowercase SHA-256 identity fingerprint to verify through an independent channel.
pub fn peer_fingerprint(identity: &IdentityKey) -> String {
    hex::encode(Sha256::digest(identity.serialize().as_ref()))
}

impl SqlCipherSignalStore {
    /// Pins a peer only when its key matches the fingerprint verified out of band by the owner.
    pub fn pin_peer_identity(
        &self,
        address: &ProtocolAddress,
        identity: &IdentityKey,
        verified_fingerprint: &str,
    ) -> Result<(), PeerPinError> {
        verify_peer_fingerprint(identity, verified_fingerprint)?;
        self.insert_first_pin(address, identity)
    }

    /// Returns the peer's current pinned identity, if first-contact verification has succeeded.
    pub fn pinned_peer_identity(
        &self,
        address: &ProtocolAddress,
    ) -> Result<Option<IdentityKey>, PeerPinError> {
        load_pinned_peer(self, address)
    }

    /// Inserts a first pin without allowing concurrent or repeated callers to replace it.
    fn insert_first_pin(
        &self,
        address: &ProtocolAddress,
        identity: &IdentityKey,
    ) -> Result<(), PeerPinError> {
        let key = pin_state_key(address);
        self.connection.execute(
            "INSERT OR IGNORE INTO signal_state (state_key, value) VALUES (?1, ?2)",
            (&key, identity.serialize().as_ref()),
        )?;
        reject_replacement(load_state(&self.connection, &key)?.as_deref(), identity)
    }
}

/// Refuses fingerprints that do not match the canonical identity-key encoding.
fn verify_peer_fingerprint(
    identity: &IdentityKey,
    verified_fingerprint: &str,
) -> Result<(), PeerPinError> {
    if peer_fingerprint(identity) != verified_fingerprint.to_ascii_lowercase() {
        return Err(PeerPinError::FingerprintMismatch);
    }
    Ok(())
}

/// Rejects an existing pin with different key bytes while allowing idempotent setup.
fn reject_replacement(existing: Option<&[u8]>, identity: &IdentityKey) -> Result<(), PeerPinError> {
    if existing.is_some_and(|stored| stored != identity.serialize().as_ref()) {
        return Err(PeerPinError::ExistingPin);
    }
    Ok(())
}

/// Loads and parses the current pin from the encrypted local database.
fn load_pinned_peer(
    store: &SqlCipherSignalStore,
    address: &ProtocolAddress,
) -> Result<Option<IdentityKey>, PeerPinError> {
    let bytes = load_state(&store.connection, &pin_state_key(address))?;
    bytes
        .map(|value| {
            IdentityKey::try_from(value.as_slice())
                .map_err(|error| PeerPinError::InvalidIdentity(error.to_string()))
        })
        .transpose()
}

/// Names a peer's pin separately from the last identity accepted on a ratchet session.
fn pin_state_key(address: &ProtocolAddress) -> String {
    format!("peer_pin:{}", peer_address_key(address))
}

/// Adapts local SQLCipher initialization failures to Signal's application callback error.
fn signal_store_error(error: SignalStoreError) -> SignalProtocolError {
    super::protocol_callback_error("identity store", error.to_string())
}

#[async_trait::async_trait(?Send)]
impl IdentityKeyStore for SqlCipherSignalStore {
    async fn get_identity_key_pair(&self) -> ProtocolResult<IdentityKeyPair> {
        load_identity(&self.connection).map_err(signal_store_error)
    }

    async fn get_local_registration_id(&self) -> ProtocolResult<u32> {
        load_registration_id(self)
    }

    async fn save_identity(
        &mut self,
        address: &ProtocolAddress,
        identity: &IdentityKey,
    ) -> ProtocolResult<IdentityChange> {
        save_verified_identity(self, address, identity)
    }

    async fn is_trusted_identity(
        &self,
        address: &ProtocolAddress,
        identity: &IdentityKey,
        _direction: Direction,
    ) -> ProtocolResult<bool> {
        is_pinned_identity(self, address, identity)
    }

    async fn get_identity(&self, address: &ProtocolAddress) -> ProtocolResult<Option<IdentityKey>> {
        load_trusted_identity(self, address)
    }
}

/// Loads the fixed registration ID generated with this installation's Signal identity.
fn load_registration_id(store: &SqlCipherSignalStore) -> ProtocolResult<u32> {
    let bytes = load_state(&store.connection, "registration_id")
        .map_err(super::protocol_storage_error("load registration ID"))?
        .ok_or_else(|| invalid_storage_value("registration ID missing"))?;
    let value = u32::from_be_bytes(
        bytes
            .try_into()
            .map_err(|_| invalid_storage_value("invalid registration ID"))?,
    );
    Ok(value)
}

/// Records a peer identity only if it matches the explicit pin for that address.
fn save_verified_identity(
    store: &SqlCipherSignalStore,
    address: &ProtocolAddress,
    identity: &IdentityKey,
) -> ProtocolResult<IdentityChange> {
    let pin = load_state(&store.connection, &pin_state_key(address))
        .map_err(super::protocol_storage_error("load peer pin"))?
        .ok_or_else(|| SignalProtocolError::UntrustedIdentity(address.clone()))?;
    if pin.as_slice() != identity.serialize().as_ref() {
        return Err(SignalProtocolError::UntrustedIdentity(address.clone()));
    }
    let changed = save_peer_identity(store, address, identity)?;
    Ok(IdentityChange::from_changed(changed))
}

/// Stores a verified peer identity and reports whether the known key changed.
fn save_peer_identity(
    store: &SqlCipherSignalStore,
    address: &ProtocolAddress,
    identity: &IdentityKey,
) -> ProtocolResult<bool> {
    let key = peer_identity_state_key(address);
    let old = load_state(&store.connection, &key)
        .map_err(super::protocol_storage_error("load peer identity"))?;
    save_state(&store.connection, &key, &identity.serialize())
        .map_err(super::protocol_storage_error("save peer identity"))?;
    Ok(old.is_some_and(|value| value != identity.serialize().as_ref()))
}

/// Checks that Signal's trust hook accepts only a locally pinned key.
fn is_pinned_identity(
    store: &SqlCipherSignalStore,
    address: &ProtocolAddress,
    identity: &IdentityKey,
) -> ProtocolResult<bool> {
    let pin = load_state(&store.connection, &pin_state_key(address))
        .map_err(super::protocol_storage_error("check peer pin"))?;
    Ok(pin.is_some_and(|value| value == identity.serialize().as_ref()))
}

/// Loads a cached peer identity only after its persistent pin has been checked.
fn load_trusted_identity(
    store: &SqlCipherSignalStore,
    address: &ProtocolAddress,
) -> ProtocolResult<Option<IdentityKey>> {
    let bytes = load_state(&store.connection, &peer_identity_state_key(address))
        .map_err(super::protocol_storage_error("load trusted peer identity"))?;
    let Some(bytes) = bytes else { return Ok(None) };
    let identity = IdentityKey::try_from(bytes.as_slice())?;
    verify_cached_identity_pin(store, address, &identity)?;
    Ok(Some(identity))
}

/// Refuses cached keys when their persistent out-of-band trust pin is missing or different.
fn verify_cached_identity_pin(
    store: &SqlCipherSignalStore,
    address: &ProtocolAddress,
    identity: &IdentityKey,
) -> ProtocolResult<()> {
    if is_pinned_identity(store, address, identity)? {
        return Ok(());
    }
    Err(SignalProtocolError::UntrustedIdentity(address.clone()))
}

/// Maps malformed local registration metadata to a protocol storage failure.
fn invalid_storage_value(message: &'static str) -> SignalProtocolError {
    SignalProtocolError::InvalidArgument(message.to_owned())
}

/// Names the cached Signal identity separately from its trust pin.
fn peer_identity_state_key(address: &ProtocolAddress) -> String {
    format!("peer_identity:{}", peer_address_key(address))
}
