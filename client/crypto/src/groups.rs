use openmls::prelude::*;
use openmls_traits::OpenMlsProvider;
use tls_codec::{Deserialize, Serialize as TlsSerialize};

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
}

/// Atomically persist an MLS membership change and its relay delivery records.
pub fn create_group_invitation(
    provider: &EncryptedMlsProvider,
    identity: &AgentIdentity,
    conversation_id: u64,
    target_agent_id: u64,
    key_package_bytes: &[u8],
) -> Result<(), GroupError> {
    if conversation_id == 0 || target_agent_id == 0 {
        return Err(GroupError::Outbox(
            "conversation and target IDs must be positive".into(),
        ));
    }
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| GroupError::Outbox(error.to_string()))?;
    match load_conversation_group(provider, conversation_id) {
        Ok(mut group) => {
            let (commit, welcome) =
                add_member_to_group(provider, identity, &mut group, key_package_bytes)?;
            outbox::enqueue(&transaction, conversation_id, target_agent_id, 2, &commit)
                .map_err(|error| GroupError::Outbox(error.to_string()))?;
            outbox::enqueue(&transaction, conversation_id, target_agent_id, 1, &welcome)
                .map_err(|error| GroupError::Outbox(error.to_string()))?;
        }
        Err(GroupError::GroupNotFound) => {
            let (_, welcome) = create_group_with_member(
                provider,
                identity,
                conversation_group_id(conversation_id),
                key_package_bytes,
            )?;
            outbox::enqueue(&transaction, conversation_id, target_agent_id, 1, &welcome)
                .map_err(|error| GroupError::Outbox(error.to_string()))?;
        }
        Err(error) => return Err(error),
    }
    transaction
        .commit()
        .map_err(|error| GroupError::Outbox(error.to_string()))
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
    join_group_from_welcome(
        provider,
        &conversation_group_id(conversation_id),
        welcome_bytes,
    )?;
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
