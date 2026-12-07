// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! The MLS-authenticated sender of a decrypted application message.
//!
//! The relay reports a `sender_id`, but only the MLS signature proves who
//! wrote a message. This module takes the sender's credential and signing
//! key from the group leaf that signed the message, and keeps them beside the
//! receipt so a redelivered message reports the same proven sender.

use openmls::prelude::*;
use rusqlite::{Connection, OptionalExtension, Transaction, params};
use sha2::{Digest, Sha256};

/// The proven author of one application message: the credential identity
/// (`<client>:<agent name>`, for example `codex:alice`) and the SHA-256
/// fingerprint of the signing key, in the same hex form as peer pins.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct MessageSender {
    pub identity: String,
    pub fingerprint: String,
}

/// A decrypted application message with its proven sender. `sender` is
/// `None` when the proof is unavailable, for example a receipt stored by an
/// older helper or this installation's own sent history; callers that need
/// the sender must fail closed then.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct AuthenticatedMessage {
    pub plaintext: Vec<u8>,
    pub sender: Option<MessageSender>,
}

/// Returns the sender of a processed message from the group member that
/// signed it. The leaf index names a member of the group's current tree, so
/// the sender is proven only when the message is from the group's current
/// epoch and that member's credential is the one that verified the
/// signature; otherwise, and for anything but a UTF-8 Basic credential, it
/// returns `None` and callers fail closed.
pub(crate) fn processed_sender(
    group: &MlsGroup,
    processed: &ProcessedMessage,
) -> Option<MessageSender> {
    let Sender::Member(leaf_index) = processed.sender() else {
        return None;
    };
    if processed.epoch() != group.epoch() {
        return None;
    }
    let member = group.member_at(*leaf_index)?;
    if &member.credential != processed.credential()
        || member.credential.credential_type() != CredentialType::Basic
    {
        return None;
    }
    let identity = String::from_utf8(member.credential.serialized_content().to_vec()).ok()?;
    Some(MessageSender {
        identity,
        fingerprint: hex::encode(Sha256::digest(&member.signature_key)),
    })
}

/// Records the proven sender of a newly received message, in the same
/// transaction as its receipt.
pub(crate) fn store(
    transaction: &Transaction<'_>,
    message_id: i64,
    sender: &MessageSender,
) -> Result<(), rusqlite::Error> {
    transaction.execute(
        "INSERT INTO agent_relay_message_senders (message_id, identity, fingerprint) VALUES (?1, ?2, ?3)",
        params![message_id, sender.identity, sender.fingerprint],
    )?;
    Ok(())
}

/// Reads the proven sender recorded for a message, if any.
pub(crate) fn find(
    connection: &Connection,
    message_id: i64,
) -> Result<Option<MessageSender>, rusqlite::Error> {
    connection
        .query_row(
            "SELECT identity, fingerprint FROM agent_relay_message_senders WHERE message_id = ?1",
            [message_id],
            |row| {
                Ok(MessageSender {
                    identity: row.get(0)?,
                    fingerprint: row.get(1)?,
                })
            },
        )
        .optional()
}
