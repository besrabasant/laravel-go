use openmls::prelude::*;
use openmls_traits::OpenMlsProvider;
use tls_codec::{Deserialize, Serialize as TlsSerialize};

use crate::{AgentIdentity, PQ_CIPHERSUITE};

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

/// Add one verified-by-protocol KeyPackage to an existing group and return its Welcome.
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
