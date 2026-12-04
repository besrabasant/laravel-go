use openmls::prelude::*;
use openmls_traits::OpenMlsProvider;
use rusqlite::OptionalExtension;
use sha2::{Digest, Sha256};
use tls_codec::{Deserialize, Serialize as TlsSerialize};

use crate::outbox::LifecycleMessageKind;
use crate::{AgentIdentity, EncryptedMlsProvider, PQ_CIPHERSUITE, outbox, receipts};

#[derive(Debug, thiserror::Error)]
pub enum GroupError {
    #[error("invalid MLS KeyPackage: {0}")]
    KeyPackage(String),
    #[error("unable to create MLS group: {0}")]
    Create(String),
    #[error("unable to add MLS group member: {0}")]
    AddMember(String),
    #[error("unable to serialize MLS Welcome: {0}")]
    Serialize(String),
    #[error("invalid MLS Welcome: {0}")]
    Welcome(String),
    #[error("no MLS group exists for this relay conversation")]
    GroupNotFound,
    #[error("unable to save MLS lifecycle delivery: {0}")]
    Outbox(String),
    #[error("relay message ID must be positive")]
    InvalidMessageId,
    #[error("relay lifecycle receipt conflicts with local MLS state")]
    ReceiptConflict,
    #[error("recipient MLS credential does not match the relay agent identity")]
    InvalidRecipientIdentity,
    #[error("recipient MLS KeyPackage uses an unsupported ciphersuite")]
    UnsupportedCiphersuite,
    #[error(
        "peer {agent_name} is not pinned; verify fingerprint {fingerprint} out of band, then pin it"
    )]
    UnverifiedPeer {
        agent_name: String,
        fingerprint: String,
    },
    #[error("peer {agent_id} already has a different pinned fingerprint")]
    PeerPinConflict { agent_id: u64 },
    #[error("peer {agent_id} has no stored identity pin")]
    PeerPinMissing { agent_id: u64 },
}

#[derive(Clone, Copy)]
enum AgentClient {
    Codex,
    Claude,
    Antigravity,
}

impl AgentClient {
    fn parse(value: &str) -> Option<Self> {
        match value {
            "codex" => Some(Self::Codex),
            "claude" => Some(Self::Claude),
            "antigravity" => Some(Self::Antigravity),
            _ => None,
        }
    }
}

#[derive(Debug, serde::Serialize)]
pub struct InvitationOperation {
    pub request_id: String,
    pub completed: bool,
}

#[derive(Debug, serde::Serialize)]
pub struct PendingInvitation {
    pub request_id: String,
    pub conversation_id: u64,
    pub target_agent_id: u64,
}

#[derive(Debug, serde::Serialize)]
pub struct PeerInspectionOperation {
    pub request_id: String,
}

#[derive(Debug, serde::Serialize)]
pub struct PinnedPeerIdentity {
    pub agent_id: u64,
    pub agent_name: String,
    pub current_fingerprint: String,
    pub historical_fingerprints: Vec<String>,
}

pub fn prepare_peer_inspection(
    provider: &EncryptedMlsProvider,
    conversation_id: u64,
    target_agent_id: u64,
) -> Result<PeerInspectionOperation, GroupError> {
    if conversation_id == 0 || target_agent_id == 0 {
        return Err(GroupError::Outbox(
            "conversation and target IDs must be positive".into(),
        ));
    }
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    if let Some(request_id) = transaction.query_row(
        "SELECT request_id FROM agent_relay_peer_inspections WHERE conversation_id = ?1 AND target_agent_id = ?2",
        rusqlite::params![conversation_id, target_agent_id], |row| row.get::<_, String>(0),
    ).optional().map_err(|error| GroupError::Outbox(error.to_string()))? {
        transaction.commit().map_err(|error| GroupError::Outbox(error.to_string()))?;
        return Ok(PeerInspectionOperation { request_id });
    }
    let mut random = [0u8; 32];
    getrandom::fill(&mut random).map_err(|error| GroupError::Outbox(error.to_string()))?;
    let request_id = hex::encode(random);
    transaction.execute(
        "INSERT INTO agent_relay_peer_inspections (conversation_id, target_agent_id, request_id) VALUES (?1, ?2, ?3)",
        rusqlite::params![conversation_id, target_agent_id, request_id],
    ).map_err(|error| GroupError::Outbox(error.to_string()))?;
    transaction
        .commit()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    Ok(PeerInspectionOperation { request_id })
}

pub fn complete_peer_inspection(
    provider: &EncryptedMlsProvider,
    conversation_id: u64,
    target_agent_id: u64,
) -> Result<(), GroupError> {
    provider.connection.execute(
        "DELETE FROM agent_relay_peer_inspections WHERE conversation_id = ?1 AND target_agent_id = ?2",
        rusqlite::params![conversation_id, target_agent_id],
    ).map_err(|error| GroupError::Outbox(error.to_string()))?;
    Ok(())
}

pub fn pending_group_invitations(
    provider: &EncryptedMlsProvider,
) -> Result<Vec<PendingInvitation>, GroupError> {
    let mut statement = provider.connection.prepare(
        "SELECT request_id, conversation_id, target_agent_id FROM agent_relay_invitation_operations WHERE completed = 0 ORDER BY rowid",
    ).map_err(|error| GroupError::Outbox(error.to_string()))?;
    let rows = statement
        .query_map([], |row| {
            Ok(PendingInvitation {
                request_id: row.get(0)?,
                conversation_id: row.get(1)?,
                target_agent_id: row.get(2)?,
            })
        })
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    rows.collect::<Result<Vec<_>, _>>()
        .map_err(|error| GroupError::Outbox(error.to_string()))
}

pub fn prepare_group_invitation(
    provider: &EncryptedMlsProvider,
    conversation_id: u64,
    target_agent_id: u64,
) -> Result<InvitationOperation, GroupError> {
    if conversation_id == 0 || target_agent_id == 0 {
        return Err(GroupError::Outbox(
            "conversation and target IDs must be positive".into(),
        ));
    }
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    let existing = transaction.query_row(
        "SELECT request_id, completed FROM agent_relay_invitation_operations WHERE conversation_id = ?1 AND target_agent_id = ?2",
        rusqlite::params![conversation_id, target_agent_id],
        |row| Ok(InvitationOperation { request_id: row.get(0)?, completed: row.get::<_, i64>(1)? != 0 }),
    ).optional().map_err(|error| GroupError::Outbox(error.to_string()))?;
    if let Some(operation) = existing {
        transaction
            .commit()
            .map_err(|error| GroupError::Outbox(error.to_string()))?;
        return Ok(operation);
    }

    let mut random = [0u8; 32];
    getrandom::fill(&mut random).map_err(|error| GroupError::Outbox(error.to_string()))?;
    let request_id = hex::encode(random);
    transaction.execute(
        "INSERT INTO agent_relay_invitation_operations (conversation_id, target_agent_id, request_id, completed) VALUES (?1, ?2, ?3, 0)",
        rusqlite::params![conversation_id, target_agent_id, request_id],
    ).map_err(|error| GroupError::Outbox(error.to_string()))?;
    transaction
        .commit()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    Ok(InvitationOperation {
        request_id,
        completed: false,
    })
}

/// Atomically persist an MLS membership change and its relay delivery records.
pub fn create_group_invitation(
    provider: &EncryptedMlsProvider,
    identity: &AgentIdentity,
    conversation_id: u64,
    target_agent_id: u64,
    key_package_bytes: &[u8],
) -> Result<(), GroupError> {
    let operation = prepare_group_invitation(provider, conversation_id, target_agent_id)?;
    create_group_invitation_once(
        provider,
        identity,
        conversation_id,
        target_agent_id,
        &operation.request_id,
        None,
        key_package_bytes,
    )?;
    Ok(())
}

pub fn create_group_invitation_once(
    provider: &EncryptedMlsProvider,
    identity: &AgentIdentity,
    conversation_id: u64,
    target_agent_id: u64,
    request_id: &str,
    expected_agent_name: Option<&str>,
    key_package_bytes: &[u8],
) -> Result<bool, GroupError> {
    if conversation_id == 0 || target_agent_id == 0 {
        return Err(GroupError::Outbox(
            "conversation and target IDs must be positive".into(),
        ));
    }
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    let operation: (String, i64) = transaction.query_row(
        "SELECT request_id, completed FROM agent_relay_invitation_operations WHERE conversation_id = ?1 AND target_agent_id = ?2",
        rusqlite::params![conversation_id, target_agent_id],
        |row| Ok((row.get(0)?, row.get(1)?)),
    ).map_err(|error| GroupError::Outbox(error.to_string()))?;
    if operation.0 != request_id {
        return Err(GroupError::Outbox(
            "invitation request ID does not match the durable local operation".into(),
        ));
    }
    if operation.1 != 0 {
        transaction
            .commit()
            .map_err(|error| GroupError::Outbox(error.to_string()))?;
        return Ok(false);
    }
    if let Some(expected_name) = expected_agent_name {
        let fingerprint = peer_fingerprint(provider, expected_name, key_package_bytes)?;
        let pinned: Option<(String, String)> = provider
            .connection
            .query_row(
                "SELECT agent_name, fingerprint FROM agent_relay_peer_pins WHERE agent_id = ?1",
                [target_agent_id as i64],
                |row| Ok((row.get(0)?, row.get(1)?)),
            )
            .optional()
            .map_err(|error| GroupError::Outbox(error.to_string()))?;
        if pinned
            .as_ref()
            .is_none_or(|(name, current)| name != expected_name || current != &fingerprint)
        {
            return Err(GroupError::UnverifiedPeer {
                agent_name: expected_name.to_owned(),
                fingerprint,
            });
        }
    }
    match load_conversation_group(provider, conversation_id) {
        Ok(mut group) => {
            let (commit, welcome) =
                add_member_to_group(provider, identity, &mut group, key_package_bytes)?;
            outbox::enqueue(
                &transaction,
                conversation_id,
                target_agent_id,
                LifecycleMessageKind::Commit,
                &commit,
            )
            .map_err(|error| GroupError::Outbox(error.to_string()))?;
            outbox::enqueue(
                &transaction,
                conversation_id,
                target_agent_id,
                LifecycleMessageKind::Welcome,
                &welcome,
            )
            .map_err(|error| GroupError::Outbox(error.to_string()))?;
        }
        Err(GroupError::GroupNotFound) => {
            let (_, welcome) = create_group_with_member(
                provider,
                identity,
                conversation_group_id(conversation_id),
                key_package_bytes,
            )?;
            outbox::enqueue(
                &transaction,
                conversation_id,
                target_agent_id,
                LifecycleMessageKind::Welcome,
                &welcome,
            )
            .map_err(|error| GroupError::Outbox(error.to_string()))?;
        }
        Err(error) => return Err(error),
    }
    transaction.execute(
        "UPDATE agent_relay_invitation_operations SET completed = 1 WHERE conversation_id = ?1 AND target_agent_id = ?2 AND request_id = ?3",
        rusqlite::params![conversation_id, target_agent_id, request_id],
    ).map_err(|error| GroupError::Outbox(error.to_string()))?;
    transaction
        .execute(
            "INSERT OR IGNORE INTO agent_relay_groups (conversation_id) VALUES (?1)",
            [conversation_id as i64],
        )
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    transaction
        .commit()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    Ok(true)
}

pub fn create_group_member_removal(
    provider: &EncryptedMlsProvider,
    identity: &AgentIdentity,
    conversation_id: u64,
    target_agent_id: u64,
    expected_agent_name: &str,
) -> Result<(), GroupError> {
    if conversation_id == 0 || target_agent_id == 0 || expected_agent_name.trim().is_empty() {
        return Err(GroupError::Outbox(
            "valid conversation, target, and agent name are required".into(),
        ));
    }
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    let mut group = load_conversation_group(provider, conversation_id)?;
    let target_index = group
        .members()
        .find(|member| {
            let credential = member.credential.serialized_content();
            std::str::from_utf8(credential).is_ok_and(|identity| {
                identity == expected_agent_name
                    || identity.ends_with(&format!(":{expected_agent_name}"))
            })
        })
        .map(|member| member.index)
        .ok_or(GroupError::InvalidRecipientIdentity)?;
    let (commit, _, _) = group
        .remove_members(provider, identity.signer(), &[target_index])
        .map_err(|error| GroupError::AddMember(error.to_string()))?;
    group
        .merge_pending_commit(provider)
        .map_err(|error| GroupError::AddMember(error.to_string()))?;
    let payload = commit
        .tls_serialize_detached()
        .map_err(|error| GroupError::Serialize(error.to_string()))?;
    outbox::enqueue(
        &transaction,
        conversation_id,
        target_agent_id,
        LifecycleMessageKind::Removal,
        &payload,
    )
    .map_err(|error| GroupError::Outbox(error.to_string()))?;
    transaction
        .commit()
        .map_err(|error| GroupError::Outbox(error.to_string()))
}

pub fn peer_fingerprint(
    provider: &EncryptedMlsProvider,
    expected_name: &str,
    key_package_bytes: &[u8],
) -> Result<String, GroupError> {
    let key_package = KeyPackageIn::tls_deserialize_exact(key_package_bytes)
        .map_err(|error| GroupError::KeyPackage(error.to_string()))?
        .validate(provider.crypto(), ProtocolVersion::Mls10)
        .map_err(|error| GroupError::KeyPackage(error.to_string()))?;
    if key_package.ciphersuite() != PQ_CIPHERSUITE {
        return Err(GroupError::UnsupportedCiphersuite);
    }
    let credential = key_package.leaf_node().credential();
    if credential.credential_type() != CredentialType::Basic {
        return Err(GroupError::InvalidRecipientIdentity);
    }
    let identity = std::str::from_utf8(credential.serialized_content())
        .map_err(|_| GroupError::InvalidRecipientIdentity)?;
    let Some((client, name)) = identity.split_once(':') else {
        return Err(GroupError::InvalidRecipientIdentity);
    };
    if AgentClient::parse(client).is_none() || name != expected_name {
        return Err(GroupError::InvalidRecipientIdentity);
    }
    Ok(hex::encode(Sha256::digest(
        key_package.leaf_node().signature_key().as_slice(),
    )))
}

pub fn pin_peer_identity(
    provider: &EncryptedMlsProvider,
    agent_id: u64,
    agent_name: &str,
    fingerprint: &str,
) -> Result<(), GroupError> {
    let canonical_fingerprint = hex::decode(fingerprint)
        .ok()
        .is_some_and(|bytes| bytes.len() == 32 && hex::encode(bytes) == fingerprint);
    if agent_id == 0
        || agent_name.trim().is_empty()
        || fingerprint.len() != 64
        || !canonical_fingerprint
    {
        return Err(GroupError::Outbox(
            "peer ID, name, and 64-character SHA-256 fingerprint are required".into(),
        ));
    }
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    let existing: Option<(String, String)> = transaction
        .query_row(
            "SELECT agent_name, fingerprint FROM agent_relay_peer_pins WHERE agent_id = ?1",
            [agent_id as i64],
            |row| Ok((row.get::<_, String>(0)?, row.get::<_, String>(1)?)),
        )
        .optional()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    if let Some((existing_name, existing_fingerprint)) = existing {
        if existing_name != agent_name || existing_fingerprint != fingerprint {
            return Err(GroupError::PeerPinConflict { agent_id });
        }
    } else {
        transaction.execute(
            "INSERT INTO agent_relay_peer_pins (agent_id, agent_name, fingerprint) VALUES (?1, ?2, ?3)",
            rusqlite::params![agent_id, agent_name, fingerprint],
        )
            .map_err(|error| GroupError::Outbox(error.to_string()))?;
    }
    transaction
        .commit()
        .map_err(|error| GroupError::Outbox(error.to_string()))
}

pub fn rotate_peer_identity_pin(
    provider: &EncryptedMlsProvider,
    agent_id: u64,
    agent_name: &str,
    old_fingerprint: &str,
    new_fingerprint: &str,
) -> Result<(), GroupError> {
    if agent_id == 0 || agent_id > i64::MAX as u64 || agent_name.trim().is_empty() {
        return Err(GroupError::PeerPinConflict { agent_id });
    }
    for fingerprint in [old_fingerprint, new_fingerprint] {
        let valid = hex::decode(fingerprint)
            .ok()
            .is_some_and(|bytes| bytes.len() == 32 && hex::encode(bytes) == fingerprint);
        if fingerprint.len() != 64 || !valid {
            return Err(GroupError::PeerPinConflict { agent_id });
        }
    }
    if old_fingerprint == new_fingerprint {
        return Err(GroupError::PeerPinConflict { agent_id });
    }

    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    let existing: Option<(String, String)> = transaction
        .query_row(
            "SELECT agent_name, fingerprint FROM agent_relay_peer_pins WHERE agent_id = ?1",
            [agent_id as i64],
            |row| Ok((row.get(0)?, row.get(1)?)),
        )
        .optional()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;

    match existing {
        Some((name, current)) if name == agent_name && current == old_fingerprint => {
            transaction.execute(
                "INSERT OR IGNORE INTO agent_relay_peer_pin_history (agent_id, fingerprint) VALUES (?1, ?2)",
                rusqlite::params![agent_id as i64, old_fingerprint],
            ).map_err(|error| GroupError::Outbox(error.to_string()))?;
            transaction
                .execute(
                    "UPDATE agent_relay_peer_pins SET fingerprint = ?1 WHERE agent_id = ?2",
                    rusqlite::params![new_fingerprint, agent_id as i64],
                )
                .map_err(|error| GroupError::Outbox(error.to_string()))?;
        }
        Some((name, current)) if name == agent_name && current == new_fingerprint => {
            let old_is_retained: bool = transaction.query_row(
                "SELECT EXISTS(SELECT 1 FROM agent_relay_peer_pin_history WHERE agent_id = ?1 AND fingerprint = ?2)",
                rusqlite::params![agent_id as i64, old_fingerprint],
                |row| row.get(0),
            ).map_err(|error| GroupError::Outbox(error.to_string()))?;
            if !old_is_retained {
                return Err(GroupError::PeerPinConflict { agent_id });
            }
        }
        _ => return Err(GroupError::PeerPinConflict { agent_id }),
    }

    transaction
        .commit()
        .map_err(|error| GroupError::Outbox(error.to_string()))
}

/// Read the locally pinned signing identity and retained rollover history for a peer.
pub fn pinned_peer_identity(
    provider: &EncryptedMlsProvider,
    agent_id: u64,
) -> Result<PinnedPeerIdentity, GroupError> {
    if agent_id == 0 || agent_id > i64::MAX as u64 {
        return Err(GroupError::PeerPinConflict { agent_id });
    }
    let (agent_name, current_fingerprint): (String, String) = provider
        .connection
        .query_row(
            "SELECT agent_name, fingerprint FROM agent_relay_peer_pins WHERE agent_id = ?1",
            [agent_id as i64],
            |row| Ok((row.get(0)?, row.get(1)?)),
        )
        .optional()
        .map_err(|error| GroupError::Outbox(error.to_string()))?
        .ok_or(GroupError::PeerPinMissing { agent_id })?;
    let mut statement = provider
        .connection
        .prepare(
            "SELECT fingerprint FROM agent_relay_peer_pin_history WHERE agent_id = ?1 ORDER BY fingerprint",
        )
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    let historical_fingerprints = statement
        .query_map([agent_id as i64], |row| row.get(0))
        .map_err(|error| GroupError::Outbox(error.to_string()))?
        .collect::<Result<Vec<String>, _>>()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    Ok(PinnedPeerIdentity {
        agent_id,
        agent_name,
        current_fingerprint,
        historical_fingerprints,
    })
}

/// Create a post-quantum MLS group, add one member from their signed KeyPackage,
/// and return the serialized Welcome for delivery to that member.
pub fn create_group_with_member<Provider: OpenMlsProvider>(
    provider: &Provider,
    identity: &AgentIdentity,
    group_id: GroupId,
    key_package_bytes: &[u8],
) -> Result<(MlsGroup, Vec<u8>), GroupError> {
    let key_package = KeyPackageIn::tls_deserialize_exact(key_package_bytes)
        .map_err(|error| GroupError::KeyPackage(error.to_string()))?
        .validate(provider.crypto(), ProtocolVersion::Mls10)
        .map_err(|error| GroupError::KeyPackage(error.to_string()))?;
    let configuration = MlsGroupCreateConfig::builder()
        .ciphersuite(PQ_CIPHERSUITE)
        .use_ratchet_tree_extension(true)
        .build();
    let mut group = MlsGroup::new_with_group_id(
        provider,
        identity.signer(),
        &configuration,
        group_id,
        identity.credential().clone(),
    )
    .map_err(|error| GroupError::Create(error.to_string()))?;
    let (_, welcome, _) = group
        .add_members(provider, identity.signer(), &[key_package])
        .map_err(|error| GroupError::AddMember(error.to_string()))?;
    group
        .merge_pending_commit(provider)
        .map_err(|error| GroupError::AddMember(error.to_string()))?;
    let welcome = welcome
        .tls_serialize_detached()
        .map_err(|error| GroupError::Serialize(error.to_string()))?;

    Ok((group, welcome))
}

/// Add one valid signed KeyPackage to an existing group and return its Commit and Welcome.
pub fn add_member_to_group<Provider: OpenMlsProvider>(
    provider: &Provider,
    identity: &AgentIdentity,
    group: &mut MlsGroup,
    key_package_bytes: &[u8],
) -> Result<(Vec<u8>, Vec<u8>), GroupError> {
    let key_package = KeyPackageIn::tls_deserialize_exact(key_package_bytes)
        .map_err(|error| GroupError::KeyPackage(error.to_string()))?
        .validate(provider.crypto(), ProtocolVersion::Mls10)
        .map_err(|error| GroupError::KeyPackage(error.to_string()))?;
    let (commit, welcome, _) = group
        .add_members(provider, identity.signer(), &[key_package])
        .map_err(|error| GroupError::AddMember(error.to_string()))?;
    group
        .merge_pending_commit(provider)
        .map_err(|error| GroupError::AddMember(error.to_string()))?;
    let commit = commit
        .tls_serialize_detached()
        .map_err(|error| GroupError::Serialize(error.to_string()))?;
    let welcome = welcome
        .tls_serialize_detached()
        .map_err(|error| GroupError::Serialize(error.to_string()))?;
    Ok((commit, welcome))
}

/// Join a group from its MLS Welcome. The Welcome carries the group ratchet tree.
pub fn join_group_from_welcome<Provider: OpenMlsProvider>(
    provider: &Provider,
    expected_group_id: &GroupId,
    welcome_bytes: &[u8],
) -> Result<MlsGroup, GroupError> {
    let message = MlsMessageIn::tls_deserialize_exact(welcome_bytes)
        .map_err(|error| GroupError::Welcome(error.to_string()))?;
    let welcome = match message.extract() {
        MlsMessageBodyIn::Welcome(welcome) => welcome,
        _ => return Err(GroupError::Welcome("message is not an MLS Welcome".into())),
    };
    let configuration = MlsGroupCreateConfig::builder()
        .ciphersuite(PQ_CIPHERSUITE)
        .use_ratchet_tree_extension(true)
        .build();
    let staged =
        StagedWelcome::new_from_welcome(provider, configuration.join_config(), welcome, None)
            .map_err(|error| GroupError::Welcome(error.to_string()))?;
    if staged.group_context().group_id() != expected_group_id {
        return Err(GroupError::Welcome(
            "Welcome belongs to a different relay conversation".into(),
        ));
    }
    staged
        .into_group(provider)
        .map_err(|error| GroupError::Welcome(error.to_string()))
}

/// Join one relay Welcome once and atomically record its delivery receipt.
pub fn join_group_from_welcome_once(
    provider: &EncryptedMlsProvider,
    message_id: i64,
    conversation_id: u64,
    local_agent_identity: &str,
    welcome_bytes: &[u8],
) -> Result<(), GroupError> {
    if message_id <= 0 {
        return Err(GroupError::InvalidMessageId);
    }
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    if let Some(receipt) = receipts::find(&transaction, message_id)
        .map_err(|error| GroupError::Outbox(error.to_string()))?
    {
        if receipt.conversation_id != conversation_id as i64
            || receipt.kind != "welcome"
            || receipt.payload_hash != receipts::payload_hash(welcome_bytes)
        {
            return Err(GroupError::ReceiptConflict);
        }
        transaction
            .commit()
            .map_err(|error| GroupError::Outbox(error.to_string()))?;
        return Ok(());
    }
    let group = join_group_from_welcome(
        provider,
        &conversation_group_id(conversation_id),
        welcome_bytes,
    )?;
    transaction
        .execute(
            "INSERT OR IGNORE INTO agent_relay_groups (conversation_id) VALUES (?1)",
            [conversation_id as i64],
        )
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    verify_group_member_pins(provider, &group, local_agent_identity)?;
    receipts::store(
        &transaction,
        message_id,
        conversation_id,
        "welcome",
        welcome_bytes,
        None,
    )
    .map_err(|error| GroupError::Outbox(error.to_string()))?;
    transaction
        .commit()
        .map_err(|error| GroupError::Outbox(error.to_string()))
}

pub(crate) fn verify_group_member_pins(
    provider: &EncryptedMlsProvider,
    group: &MlsGroup,
    local_agent_identity: &str,
) -> Result<(), GroupError> {
    for member in group.members() {
        let identity = std::str::from_utf8(member.credential.serialized_content())
            .map_err(|_| GroupError::InvalidRecipientIdentity)?;
        if identity == local_agent_identity {
            continue;
        }
        let Some((client, name)) = identity.split_once(':') else {
            return Err(GroupError::InvalidRecipientIdentity);
        };
        if AgentClient::parse(client).is_none() {
            return Err(GroupError::InvalidRecipientIdentity);
        }
        let fingerprint = hex::encode(Sha256::digest(&member.signature_key));
        let pinned: Option<String> = provider
            .connection
            .query_row(
                "SELECT fingerprint FROM agent_relay_peer_pins WHERE agent_name = ?1",
                [name],
                |row| row.get(0),
            )
            .optional()
            .map_err(|error| GroupError::Outbox(error.to_string()))?;
        let retained: bool = provider
            .connection
            .query_row(
                "SELECT EXISTS(SELECT 1 FROM agent_relay_peer_pin_history WHERE agent_id = (SELECT agent_id FROM agent_relay_peer_pins WHERE agent_name = ?1) AND fingerprint = ?2)",
                rusqlite::params![name, fingerprint],
                |row| row.get(0),
            )
            .map_err(|error| GroupError::Outbox(error.to_string()))?;
        if pinned.as_deref() != Some(fingerprint.as_str()) && !retained {
            return Err(GroupError::UnverifiedPeer {
                agent_name: name.to_owned(),
                fingerprint,
            });
        }
    }
    Ok(())
}

pub fn conversation_group_id(conversation_id: u64) -> GroupId {
    GroupId::from_slice(&conversation_id.to_be_bytes())
}

pub fn load_conversation_group<Provider: OpenMlsProvider>(
    provider: &Provider,
    conversation_id: u64,
) -> Result<MlsGroup, GroupError> {
    MlsGroup::load(provider.storage(), &conversation_group_id(conversation_id))
        .map_err(|error| GroupError::Welcome(error.to_string()))?
        .ok_or(GroupError::GroupNotFound)
}
