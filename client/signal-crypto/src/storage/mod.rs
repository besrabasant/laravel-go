// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! SQLCipher-backed persistence for Signal's ratchet and prekey state.

use std::path::Path;
use std::rc::Rc;

use agent_relay_storage_key::{
    SecretStore, StorageKeyError, load_storage_key, provision_storage_key,
};
use libsignal_protocol::{IdentityKeyPair, SignalProtocolError};
use rand::TryRngCore as _;
use rusqlite::{Connection, OptionalExtension};
use zeroize::Zeroizing;

mod identity;
mod outbox;
mod prekeys;
mod sender_keys;
mod sessions;
mod transaction;

pub use identity::{PeerPinError, peer_fingerprint};
pub use outbox::{SignalOutboundMessage, SignalOutboxError};
pub use transaction::SignalStoreTransaction;

/// Reports SQLCipher, schema, and identity initialization failures.
#[derive(Debug, thiserror::Error)]
pub enum SignalStoreError {
    /// The supplied database key did not unlock or initialize the encrypted database.
    #[error("unable to open encrypted Signal protocol storage: {0}")]
    Database(#[from] rusqlite::Error),
    /// A Signal identity row is absent from a database that was already initialized.
    #[error("the SQLCipher database has no provisioned Signal identity")]
    MissingIdentity,
    /// Signal rejected persisted identity bytes as invalid.
    #[error("stored Signal identity is invalid: {0}")]
    Identity(#[from] SignalProtocolError),
    /// The credential store could not provision or retrieve this database's key.
    #[error("Signal storage key is unavailable: {0}")]
    Credential(#[from] StorageKeyError),
    /// A registration ID must fit Signal's 14-bit local identifier range.
    #[error("Signal registration ID must be in range 1..=16383")]
    InvalidRegistrationId,
}

/// Stores Signal sessions, private prekeys, identities, and sender-key state in SQLCipher.
#[derive(Clone)]
pub struct SqlCipherSignalStore {
    /// Owns the encrypted database connection used by all Signal store traits.
    connection: Rc<Connection>,
}

/// Opens encrypted Signal state and provisions its identity only when the database is empty.
///
/// The caller must keep `storage_key` in the operating system's credential store and must not
/// recreate it when an existing database fails to unlock.
pub fn open_sqlcipher_signal_store(
    path: impl AsRef<Path>,
    storage_key: &[u8; 32],
    registration_id: u32,
) -> Result<SqlCipherSignalStore, SignalStoreError> {
    validate_registration_id(registration_id)?;
    let connection = open_encrypted_database(path, storage_key)?;
    initialize_schema(&connection)?;
    provision_identity(&connection, registration_id)?;
    Ok(SqlCipherSignalStore {
        connection: Rc::new(connection),
    })
}

/// Opens a client database while preserving its existing OS credential-store key.
pub fn open_signal_store_with_secret_store(
    path: impl AsRef<Path>,
    installation_id: &str,
    registration_id: u32,
    secret_store: &impl SecretStore,
) -> Result<SqlCipherSignalStore, SignalStoreError> {
    let key = load_or_provision_storage_key(path.as_ref(), installation_id, secret_store)?;
    open_sqlcipher_signal_store(path, &key, registration_id)
}

/// Loads keys for existing database files and provisions only for a new path.
fn load_or_provision_storage_key(
    path: &Path,
    installation_id: &str,
    secret_store: &impl SecretStore,
) -> Result<zeroize::Zeroizing<[u8; 32]>, SignalStoreError> {
    if path.exists() {
        return Ok(load_storage_key(secret_store, installation_id)?);
    }
    Ok(provision_storage_key(secret_store, installation_id)?)
}

/// Applies SQLCipher configuration before accessing any page from the database.
fn open_encrypted_database(
    path: impl AsRef<Path>,
    storage_key: &[u8; 32],
) -> Result<Connection, rusqlite::Error> {
    let connection = Connection::open(path)?;
    let key = Zeroizing::new(format!("x'{}'", hex::encode(storage_key)));
    connection.pragma_update(None, "key", key.as_str())?;
    connection.pragma_update(None, "foreign_keys", "ON")?;
    Ok(connection)
}

/// Creates the versioned schema used exclusively by this Signal adapter.
fn initialize_schema(connection: &Connection) -> Result<(), rusqlite::Error> {
    connection.execute_batch(
        "CREATE TABLE IF NOT EXISTS signal_state (state_key TEXT PRIMARY KEY, value BLOB NOT NULL);",
    )?;
    outbox::initialize_outbox_schema(connection)
}

/// Creates identity records once and rejects corrupted partial initialization.
fn provision_identity(
    connection: &Connection,
    registration_id: u32,
) -> Result<(), SignalStoreError> {
    connection.execute_batch("BEGIN IMMEDIATE")?;
    let result = provision_identity_in_transaction(connection, registration_id);
    match result {
        Ok(()) => connection.execute_batch("COMMIT")?,
        Err(error) => {
            let _ = connection.execute_batch("ROLLBACK");
            return Err(error);
        }
    }
    Ok(())
}

/// Creates or validates the complete local identity pair while holding the initialization lock.
fn provision_identity_in_transaction(
    connection: &Connection,
    registration_id: u32,
) -> Result<(), SignalStoreError> {
    match load_state(connection, "local_identity")? {
        Some(_) => validate_saved_registration_id(connection)?,
        None => create_local_identity(connection, registration_id)?,
    }
    Ok(())
}

/// Generates and persists a local Signal identity with its stable registration ID.
fn create_local_identity(
    connection: &Connection,
    registration_id: u32,
) -> Result<(), SignalStoreError> {
    let mut random = rand::rngs::OsRng.unwrap_err();
    let identity = IdentityKeyPair::generate(&mut random);
    save_state(connection, "local_identity", &identity.serialize())?;
    save_state(
        connection,
        "registration_id",
        &registration_id.to_be_bytes(),
    )?;
    Ok(())
}

/// Confirms that both identity fields exist and the registration ID has the expected size.
fn validate_saved_registration_id(connection: &Connection) -> Result<(), SignalStoreError> {
    let _identity = load_identity(connection)?;
    let bytes = load_state(connection, "registration_id")?
        .ok_or(SignalStoreError::InvalidRegistrationId)?;
    let registration_id: u32 = bytes
        .as_slice()
        .try_into()
        .map(u32::from_be_bytes)
        .map_err(|_| SignalStoreError::InvalidRegistrationId)?;
    if !(1..=16_383).contains(&registration_id) {
        return Err(SignalStoreError::InvalidRegistrationId);
    }
    Ok(())
}

/// Rejects invalid registration IDs before creating a database or key material.
fn validate_registration_id(registration_id: u32) -> Result<(), SignalStoreError> {
    if !(1..=16_383).contains(&registration_id) {
        return Err(SignalStoreError::InvalidRegistrationId);
    }
    Ok(())
}

/// Loads a value by its namespace-qualified primary key.
pub(crate) fn load_state(
    connection: &Connection,
    key: &str,
) -> Result<Option<Vec<u8>>, rusqlite::Error> {
    connection
        .query_row(
            "SELECT value FROM signal_state WHERE state_key = ?1",
            [key],
            |row| row.get(0),
        )
        .optional()
}

/// Inserts or replaces a value by its namespace-qualified primary key.
pub(crate) fn save_state(
    connection: &Connection,
    key: &str,
    value: &[u8],
) -> Result<(), rusqlite::Error> {
    connection.execute(
        "INSERT INTO signal_state (state_key, value) VALUES (?1, ?2) ON CONFLICT(state_key) DO UPDATE SET value = excluded.value",
        (key, value),
    )?;
    Ok(())
}

/// Removes an optional one-time key after successful Signal prekey processing.
pub(crate) fn remove_state(connection: &Connection, key: &str) -> Result<(), rusqlite::Error> {
    connection.execute("DELETE FROM signal_state WHERE state_key = ?1", [key])?;
    Ok(())
}

/// Reads the serialized local identity keypair from encrypted storage.
pub(crate) fn load_identity(connection: &Connection) -> Result<IdentityKeyPair, SignalStoreError> {
    let bytes =
        load_state(connection, "local_identity")?.ok_or(SignalStoreError::MissingIdentity)?;
    Ok(IdentityKeyPair::try_from(bytes.as_slice())?)
}

/// Adapts an SQL error to Signal's callback error used by storage trait methods.
pub(crate) fn protocol_storage_error(
    operation: &'static str,
) -> impl FnOnce(rusqlite::Error) -> SignalProtocolError {
    move |error| protocol_callback_error(operation, error.to_string())
}

/// Converts storage diagnostics into a panic-safe payload accepted by libsignal.
pub(crate) fn protocol_callback_error(
    operation: &'static str,
    message: String,
) -> SignalProtocolError {
    SignalProtocolError::for_application_callback(operation)(CallbackStorageError(message))
}

/// Owns text diagnostics so callback errors satisfy libsignal's unwind-safety requirement.
#[derive(Debug)]
struct CallbackStorageError(String);

impl std::fmt::Display for CallbackStorageError {
    fn fmt(&self, formatter: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        formatter.write_str(&self.0)
    }
}

impl std::error::Error for CallbackStorageError {}

impl SqlCipherSignalStore {
    /// Starts a SQLite write transaction shared by all cloned trait-store adapters.
    ///
    /// The local bridge must serialize operations for one installation. Keep this guard alive
    /// across ratchet mutation and outbox persistence, then commit before calling the relay.
    pub fn begin_signal_transaction(&self) -> Result<SignalStoreTransaction, rusqlite::Error> {
        transaction::begin_signal_transaction(self.connection.clone())
    }
}
