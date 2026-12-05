use rusqlite::{Connection, Transaction, params};
use serde::Serialize;

#[derive(Clone, Copy)]
#[repr(i64)]
pub(crate) enum LifecycleMessageKind {
    Welcome = 1,
    Commit = 2,
    Removal = 3,
    IdentityCommit = 4,
}

#[derive(Debug, Clone, Serialize)]
pub struct LifecycleOutboxEntry {
    pub id: i64,
    pub conversation_id: i64,
    pub target_agent_id: i64,
    pub kind: String,
    pub payload_hex: String,
}

pub(crate) fn enqueue(
    transaction: &Transaction<'_>,
    conversation_id: u64,
    target_agent_id: u64,
    kind: LifecycleMessageKind,
    payload: &[u8],
) -> Result<(), rusqlite::Error> {
    transaction.execute(
        "INSERT INTO agent_relay_lifecycle_outbox (conversation_id, target_agent_id, kind, payload) VALUES (?1, ?2, ?3, ?4)",
        params![conversation_id, target_agent_id, kind as i64, payload],
    )?;
    Ok(())
}

pub(crate) fn pending(
    connection: &Connection,
) -> Result<Vec<LifecycleOutboxEntry>, rusqlite::Error> {
    let mut statement = connection.prepare(
        "SELECT id, conversation_id, target_agent_id, kind, payload FROM agent_relay_lifecycle_outbox ORDER BY id",
    )?;
    let rows = statement.query_map([], |row| {
        let kind: i64 = row.get(3)?;
        let kind = match kind {
            1 => "welcome",
            2 => "commit",
            3 => "removal",
            4 => "identity_commit",
            _ => return Err(rusqlite::Error::InvalidQuery),
        };
        Ok(LifecycleOutboxEntry {
            id: row.get(0)?,
            conversation_id: row.get(1)?,
            target_agent_id: row.get(2)?,
            kind: kind.into(),
            payload_hex: hex::encode(row.get::<_, Vec<u8>>(4)?),
        })
    })?;
    rows.collect()
}

pub(crate) fn acknowledge(connection: &Connection, id: i64) -> Result<(), rusqlite::Error> {
    connection.execute(
        "DELETE FROM agent_relay_lifecycle_outbox WHERE id = ?1",
        [id],
    )?;
    Ok(())
}
