// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Durable ciphertext outbox committed atomically with Signal ratchet advancement.

use rusqlite::{Connection, OptionalExtension, params};

use super::{SqlCipherSignalStore, transaction::SignalStoreTransaction};

/// Describes one ciphertext that must be retried until the relay accepts it.
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct SignalOutboundMessage {
    /// Stable caller-provided key used to make relay retries idempotent.
    pub idempotency_key: String,
    /// Relay conversation that owns this targeted encrypted delivery.
    pub conversation_id: i64,
    /// Recipient agent identity selected for pairwise encryption.
    pub recipient_agent_id: i64,
    /// Exact serialized Signal ciphertext; retries must not advance the ratchet again.
    pub ciphertext: Vec<u8>,
}

/// Reports invalid outbox requests, inconsistent idempotency reuse, or encrypted-store failures.
#[derive(Debug, thiserror::Error)]
pub enum SignalOutboxError {
    /// Outbound ciphertext lacks a stable routing key or valid opaque message body.
    #[error("outbound Signal message is invalid")]
    InvalidMessage,
    /// An idempotency key already identifies different routing data or ciphertext.
    #[error("outbound idempotency key conflicts with a stored message")]
    IdempotencyConflict,
    /// SQLCipher could not persist or read the local outbound queue.
    #[error("Signal outbox storage failed: {0}")]
    Storage(#[from] rusqlite::Error),
}

/// Creates the durable table used by send operations and retry recovery.
pub(super) fn initialize_outbox_schema(connection: &Connection) -> Result<(), rusqlite::Error> {
    connection.execute_batch("CREATE TABLE IF NOT EXISTS signal_outbox (idempotency_key TEXT PRIMARY KEY, conversation_id INTEGER NOT NULL, recipient_agent_id INTEGER NOT NULL, ciphertext BLOB NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);")
}

impl SignalStoreTransaction {
    /// Persists ciphertext in the same SQL transaction as its ratchet update.
    pub fn queue_signal_outbound(
        &self,
        message: &SignalOutboundMessage,
    ) -> Result<(), SignalOutboxError> {
        validate_outbound_message(message)?;
        insert_or_check_existing(&self.connection, message)
    }

    /// Removes an outbox entry only after the relay durably accepts its idempotent send.
    pub fn complete_signal_outbound(&self, idempotency_key: &str) -> Result<(), SignalOutboxError> {
        if idempotency_key.is_empty() {
            return Err(SignalOutboxError::InvalidMessage);
        }
        self.connection.execute(
            "DELETE FROM signal_outbox WHERE idempotency_key = ?1",
            [idempotency_key],
        )?;
        Ok(())
    }
}

impl SqlCipherSignalStore {
    /// Returns ciphertext waiting for delivery without changing its idempotency key or bytes.
    pub fn pending_signal_outbox(&self) -> Result<Vec<SignalOutboundMessage>, SignalOutboxError> {
        Ok(load_pending_messages(&self.connection)?)
    }
}

/// Rejects missing routing data or ciphertext before inserting any durable work.
fn validate_outbound_message(message: &SignalOutboundMessage) -> Result<(), SignalOutboxError> {
    if message.idempotency_key.is_empty()
        || message.idempotency_key.len() > 256
        || message.conversation_id <= 0
        || message.recipient_agent_id <= 0
        || message.ciphertext.is_empty()
    {
        return Err(SignalOutboxError::InvalidMessage);
    }
    Ok(())
}

/// Inserts a new outbox record or accepts only a byte-identical idempotent retry.
fn insert_or_check_existing(
    connection: &Connection,
    message: &SignalOutboundMessage,
) -> Result<(), SignalOutboxError> {
    connection.execute("INSERT OR IGNORE INTO signal_outbox (idempotency_key, conversation_id, recipient_agent_id, ciphertext) VALUES (?1, ?2, ?3, ?4)", params![message.idempotency_key, message.conversation_id, message.recipient_agent_id, message.ciphertext])?;
    verify_existing_message(connection, message)
}

/// Prevents reusing an idempotency key for a different recipient or ciphertext.
fn verify_existing_message(
    connection: &Connection,
    expected: &SignalOutboundMessage,
) -> Result<(), SignalOutboxError> {
    let stored = load_outbound_message(connection, &expected.idempotency_key)?;
    if stored.as_ref() != Some(expected) {
        return Err(SignalOutboxError::IdempotencyConflict);
    }
    Ok(())
}

/// Reads one record by its unique caller-provided retry key.
fn load_outbound_message(
    connection: &Connection,
    key: &str,
) -> Result<Option<SignalOutboundMessage>, rusqlite::Error> {
    connection.query_row("SELECT idempotency_key, conversation_id, recipient_agent_id, ciphertext FROM signal_outbox WHERE idempotency_key = ?1", [key], map_outbound_row).optional()
}

/// Lists all pending records in insertion order so retries remain deterministic.
fn load_pending_messages(
    connection: &Connection,
) -> Result<Vec<SignalOutboundMessage>, rusqlite::Error> {
    let mut query = connection.prepare("SELECT idempotency_key, conversation_id, recipient_agent_id, ciphertext FROM signal_outbox ORDER BY rowid")?;
    query.query_map([], map_outbound_row)?.collect()
}

/// Decodes one SQLCipher row into its validated relay-send envelope.
fn map_outbound_row(row: &rusqlite::Row<'_>) -> Result<SignalOutboundMessage, rusqlite::Error> {
    Ok(SignalOutboundMessage {
        idempotency_key: row.get(0)?,
        conversation_id: row.get(1)?,
        recipient_agent_id: row.get(2)?,
        ciphertext: row.get(3)?,
    })
}
