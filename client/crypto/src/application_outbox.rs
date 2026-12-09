use rusqlite::{Connection, OptionalExtension, Transaction, params};
use serde::Serialize;

#[derive(Debug, Clone, Serialize)]
pub struct ApplicationOutboxEntry {
    pub idempotency_key: String,
    pub conversation_id: i64,
    pub ciphertext_hex: String,
}

pub(crate) struct StoredApplicationMessage {
    pub conversation_id: i64,
    pub payload_hash: Vec<u8>,
    pub ciphertext: Option<Vec<u8>>,
    pub plaintext: Option<Vec<u8>>,
    pub relay_message_id: Option<i64>,
}

pub(crate) fn find(
    connection: &Connection,
    idempotency_key: &str,
) -> Result<Option<StoredApplicationMessage>, rusqlite::Error> {
    connection
        .query_row(
            "SELECT conversation_id, payload_hash, ciphertext, plaintext, relay_message_id FROM agent_relay_application_outbox WHERE idempotency_key = ?1",
            [idempotency_key],
            |row| {
                Ok(StoredApplicationMessage {
                    conversation_id: row.get(0)?,
                    payload_hash: row.get(1)?,
                    ciphertext: row.get(2)?,
                    plaintext: row.get(3)?,
                    relay_message_id: row.get(4)?,
                })
            },
        )
        .optional()
}

pub(crate) fn enqueue(
    transaction: &Transaction<'_>,
    idempotency_key: &str,
    conversation_id: u64,
    payload_hash: &[u8],
    ciphertext: &[u8],
    plaintext: &[u8],
) -> Result<(), rusqlite::Error> {
    transaction.execute(
        "INSERT INTO agent_relay_application_outbox (idempotency_key, conversation_id, payload_hash, ciphertext, plaintext) VALUES (?1, ?2, ?3, ?4, ?5)",
        params![idempotency_key, conversation_id as i64, payload_hash, ciphertext, plaintext],
    )?;
    Ok(())
}

pub(crate) fn pending(
    connection: &Connection,
) -> Result<Vec<ApplicationOutboxEntry>, rusqlite::Error> {
    let mut statement = connection.prepare(
        "SELECT idempotency_key, conversation_id, ciphertext FROM agent_relay_application_outbox WHERE relay_message_id IS NULL AND idempotency_key NOT IN (SELECT idempotency_key FROM agent_relay_application_rejections) ORDER BY rowid",
    )?;
    let rows = statement.query_map([], |row| {
        let ciphertext: Option<Vec<u8>> = row.get(2)?;
        Ok(ApplicationOutboxEntry {
            idempotency_key: row.get(0)?,
            conversation_id: row.get(1)?,
            ciphertext_hex: hex::encode(ciphertext.ok_or(rusqlite::Error::InvalidQuery)?),
        })
    })?;
    rows.collect()
}

pub(crate) fn mark_delivered(
    transaction: &Transaction<'_>,
    idempotency_key: &str,
    message_id: i64,
) -> Result<usize, rusqlite::Error> {
    transaction.execute(
        "UPDATE agent_relay_application_outbox SET relay_message_id = ?1, ciphertext = NULL, plaintext = NULL WHERE idempotency_key = ?2 AND relay_message_id IS NULL",
        params![message_id, idempotency_key],
    )
}

/// Sets aside an undelivered message the relay refused for good, keeping it
/// in the outbox with the reason so it no longer blocks later sends.
/// Returns whether the message is now set aside; false when it is unknown
/// or was already delivered.
pub(crate) fn mark_rejected(
    transaction: &Transaction<'_>,
    idempotency_key: &str,
    reason: &str,
) -> Result<bool, rusqlite::Error> {
    transaction.execute(
        "INSERT OR IGNORE INTO agent_relay_application_rejections (idempotency_key, reason, rejected_at) SELECT idempotency_key, ?2, unixepoch() FROM agent_relay_application_outbox WHERE idempotency_key = ?1 AND relay_message_id IS NULL",
        params![idempotency_key, reason],
    )?;
    transaction
        .query_row(
            "SELECT 1 FROM agent_relay_application_rejections WHERE idempotency_key = ?1",
            [idempotency_key],
            |_| Ok(()),
        )
        .optional()
        .map(|found| found.is_some())
}
