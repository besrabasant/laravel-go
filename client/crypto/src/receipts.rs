use rusqlite::{Connection, OptionalExtension, Transaction, params};
use sha2::{Digest, Sha256};

pub(crate) struct MessageReceipt {
    pub conversation_id: i64,
    pub kind: String,
    pub payload_hash: Vec<u8>,
    pub plaintext: Option<Vec<u8>>,
}

pub(crate) fn find(
    connection: &Connection,
    message_id: i64,
) -> Result<Option<MessageReceipt>, rusqlite::Error> {
    connection
        .query_row(
            "SELECT conversation_id, kind, payload_hash, plaintext FROM agent_relay_message_receipts WHERE message_id = ?1",
            [message_id],
            |row| {
                Ok(MessageReceipt {
                    conversation_id: row.get(0)?,
                    kind: row.get(1)?,
                    payload_hash: row.get(2)?,
                    plaintext: row.get(3)?,
                })
            },
        )
        .optional()
}

pub(crate) fn store(
    transaction: &Transaction<'_>,
    message_id: i64,
    conversation_id: u64,
    kind: &str,
    ciphertext: &[u8],
    plaintext: Option<&[u8]>,
) -> Result<(), rusqlite::Error> {
    let payload_hash = Sha256::digest(ciphertext);
    transaction.execute(
        "INSERT INTO agent_relay_message_receipts (message_id, conversation_id, kind, payload_hash, plaintext) VALUES (?1, ?2, ?3, ?4, ?5)",
        params![message_id, conversation_id, kind, payload_hash.as_slice(), plaintext],
    )?;
    Ok(())
}

pub(crate) fn acknowledge(connection: &Connection, message_id: i64) -> Result<(), rusqlite::Error> {
    connection.execute(
        "UPDATE agent_relay_message_receipts SET acknowledged = 1 WHERE message_id = ?1",
        [message_id],
    )?;
    Ok(())
}

pub(crate) fn payload_hash(ciphertext: &[u8]) -> Vec<u8> {
    Sha256::digest(ciphertext).to_vec()
}
