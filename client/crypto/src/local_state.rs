// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! Local state an installation keeps per relay conversation and per peer,
//! listed and forgotten without touching the installation's own identity.
//! Used to clear state left behind when the relay it was built against is
//! replaced by another one that reuses conversation and agent numbers.

use openmls_traits::OpenMlsProvider;
use rusqlite::{Connection, params};
use serde::Serialize;

use crate::{
    EncryptedMlsProvider, groups::load_conversation_group, roster::group_member_identities,
};

/// Every table holding state for one conversation, in deletion order.
const CONVERSATION_TABLES: [&str; 6] = [
    "agent_relay_lifecycle_outbox",
    "agent_relay_application_outbox",
    "agent_relay_message_receipts",
    "agent_relay_invitation_operations",
    "agent_relay_peer_inspections",
    "agent_relay_groups",
];

/// One conversation the installation holds state for, with its group's
/// member identities when it has a group.
#[derive(Debug, Serialize)]
pub struct LocalConversation {
    pub conversation_id: i64,
    pub members: Option<Vec<String>>,
}

/// One pinned peer: the relay agent number and the name it was pinned as.
#[derive(Debug, Serialize)]
pub struct LocalPeerPin {
    pub agent_id: i64,
    pub agent_name: String,
}

/// The conversations and peer pins an installation holds locally.
#[derive(Debug, Serialize)]
pub struct LocalState {
    pub conversations: Vec<LocalConversation>,
    pub pins: Vec<LocalPeerPin>,
}

/// Lists the conversations and peer pins held locally.
pub fn local_state(provider: &EncryptedMlsProvider) -> Result<LocalState, rusqlite::Error> {
    let conversations = conversation_ids(&provider.connection)?
        .into_iter()
        .map(|conversation_id| LocalConversation {
            conversation_id,
            members: group_member_identities(provider, conversation_id as u64).ok(),
        })
        .collect();
    Ok(LocalState {
        conversations,
        pins: peer_pins(&provider.connection)?,
    })
}

/// Forgets everything held for one conversation: its MLS group, queued
/// messages, receipts and invitations. The installation's identity stays.
pub fn forget_conversation(
    provider: &EncryptedMlsProvider,
    conversation_id: i64,
) -> Result<(), String> {
    if let Ok(mut group) = load_conversation_group(provider, conversation_id as u64) {
        group
            .delete(provider.storage())
            .map_err(|error| error.to_string())?;
    }
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| error.to_string())?;
    delete_conversation_rows(&transaction, conversation_id).map_err(|error| error.to_string())?;
    transaction.commit().map_err(|error| error.to_string())
}

/// Forgets the pin for one peer agent number, so the next contact pins the
/// agent that number belongs to now.
pub fn forget_peer_pin(
    provider: &EncryptedMlsProvider,
    agent_id: i64,
) -> Result<(), rusqlite::Error> {
    let transaction = provider.unchecked_transaction()?;
    transaction.execute(
        "DELETE FROM agent_relay_peer_pin_history WHERE agent_id = ?1",
        [agent_id],
    )?;
    transaction.execute(
        "DELETE FROM agent_relay_peer_pins WHERE agent_id = ?1",
        [agent_id],
    )?;
    transaction.commit()
}

/// Deletes one conversation's rows, rejections and senders before the
/// outbox and receipts they point at.
fn delete_conversation_rows(
    connection: &Connection,
    conversation_id: i64,
) -> Result<(), rusqlite::Error> {
    connection.execute(
        "DELETE FROM agent_relay_application_rejections WHERE idempotency_key IN (SELECT idempotency_key FROM agent_relay_application_outbox WHERE conversation_id = ?1)",
        params![conversation_id],
    )?;
    connection.execute(
        "DELETE FROM agent_relay_message_senders WHERE message_id IN (SELECT message_id FROM agent_relay_message_receipts WHERE conversation_id = ?1)",
        params![conversation_id],
    )?;
    for table in CONVERSATION_TABLES {
        connection.execute(
            &format!("DELETE FROM {table} WHERE conversation_id = ?1"),
            params![conversation_id],
        )?;
    }
    Ok(())
}

/// Every conversation number that appears in any per-conversation table.
fn conversation_ids(connection: &Connection) -> Result<Vec<i64>, rusqlite::Error> {
    let query = CONVERSATION_TABLES
        .iter()
        .map(|table| format!("SELECT conversation_id FROM {table}"))
        .collect::<Vec<_>>()
        .join(" UNION ");
    let mut statement = connection.prepare(&format!("{query} ORDER BY 1"))?;
    let ids = statement.query_map([], |row| row.get(0))?.collect();
    ids
}

/// Every pinned peer.
fn peer_pins(connection: &Connection) -> Result<Vec<LocalPeerPin>, rusqlite::Error> {
    let mut statement = connection
        .prepare("SELECT agent_id, agent_name FROM agent_relay_peer_pins ORDER BY agent_id")?;
    let pins = statement
        .query_map([], |row| {
            Ok(LocalPeerPin {
                agent_id: row.get(0)?,
                agent_name: row.get(1)?,
            })
        })?
        .collect();
    pins
}
