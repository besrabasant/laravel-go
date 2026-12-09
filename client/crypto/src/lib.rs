// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! End-to-end message protection for local agent clients.
//!
//! MLS operations are intended to run on the agent host. The relay transports
//! opaque MLS envelopes separately; its legacy message path remains plaintext.

use std::{path::Path, rc::Rc};

use openmls::prelude::*;
use openmls_basic_credential::SignatureKeyPair;
use openmls_rust_crypto::RustCrypto;
use openmls_sqlite_storage::{Codec, SqliteStorageProvider};
use openmls_traits::{OpenMlsProvider, signatures::Signer};
use rusqlite::{Connection, OptionalExtension};
use serde::{Serialize, de::DeserializeOwned};
use sha2::Digest;
use tls_codec::{Deserialize, Serialize as TlsSerialize};

mod application_outbox;
mod groups;
mod local_state;
mod message_sender;
mod outbox;
mod receipts;
mod roster;
mod secrets;

pub use application_outbox::ApplicationOutboxEntry;
pub use groups::{
    GroupError, InvitationOperation, PeerInspectionOperation, PendingInvitation,
    PinnedPeerIdentity, add_member_to_group, complete_peer_inspection, conversation_group_id,
    create_group_invitation, create_group_invitation_once, create_group_member_removal,
    create_group_with_member, join_group_from_welcome, join_group_from_welcome_once,
    load_conversation_group, peer_fingerprint, pending_group_invitations, pin_peer_identity,
    pinned_peer_identity, prepare_group_invitation, prepare_peer_inspection,
    rotate_peer_identity_pin,
};
pub use local_state::{
    LocalConversation, LocalPeerPin, LocalState, forget_conversation, forget_peer_pin, local_state,
};
pub use message_sender::{AuthenticatedMessage, MessageSender};
pub use outbox::LifecycleOutboxEntry;
pub use roster::group_member_identities;
pub use secrets::{
    SecretStore, StorageKeyError, SystemSecretStore, load_storage_key, provision_storage_key,
};
use secrets::{load_identity_public_key, store_identity_public_key};

pub const PQ_CIPHERSUITE: Ciphersuite = Ciphersuite::MLS_256_MLKEM1024_AES256GCM_SHA384_MLDSA87;

#[derive(Debug, thiserror::Error)]
pub enum ProviderError {
    #[error("SQLCipher support is unavailable in the linked SQLite library")]
    SqlCipherUnavailable,
    #[error("unable to initialize encrypted MLS storage")]
    Storage(#[from] rusqlite::Error),
    #[error("unable to initialize OpenMLS storage schema: {0}")]
    Migrations(String),
}

#[derive(Debug, thiserror::Error)]
pub enum MessageError {
    #[error("unable to create MLS application message: {0}")]
    Encrypt(String),
    #[error("invalid MLS message encoding: {0}")]
    Decode(String),
    #[error("MLS rejected the incoming message: {0}")]
    Process(String),
    #[error("the incoming MLS message is not an application message")]
    NotApplicationMessage,
    #[error("relay message ID must be positive")]
    InvalidMessageId,
    #[error("relay message receipt conflicts with local MLS state")]
    ReceiptConflict,
    #[error("unable to persist local MLS message receipt: {0}")]
    ReceiptStorage(String),
    #[error("application message idempotency key must contain 1 to 256 bytes")]
    InvalidIdempotencyKey,
    #[error("application message idempotency key conflicts with its local send record")]
    ApplicationOutboxConflict,
    #[error("unable to persist local application message outbox: {0}")]
    ApplicationOutboxStorage(String),
}

pub struct EncryptedApplicationMessage {
    pub ciphertext: Vec<u8>,
    pub existing_message_id: Option<i64>,
}

#[derive(Debug, thiserror::Error)]
pub enum IdentityError {
    #[error("agent identity must contain 1 to 256 bytes")]
    InvalidAgentIdentity,
    #[error("unable to create MLS signing identity: {0}")]
    Create(String),
    #[error("the saved MLS identity has no matching private signing key in encrypted storage")]
    MissingSigningKey,
    #[error("no MLS identity is provisioned for this installation")]
    MissingIdentity,
    #[error("unable to persist MLS signing identity: {0}")]
    Storage(String),
    #[error("unable to create MLS key package: {0}")]
    KeyPackage(String),
    #[error("unable to rotate MLS signing identity: {0}")]
    Rotation(String),
}

#[derive(Debug, Serialize)]
pub struct IdentityRotation {
    pub rotation_id: String,
    pub fingerprint: String,
    pub updated_groups: usize,
    pub resumed: bool,
}

/// A device identity whose private signing key is kept in the encrypted MLS provider.
pub struct AgentIdentity {
    credential: CredentialWithKey,
    signer: SignatureKeyPair,
}

impl AgentIdentity {
    pub fn credential(&self) -> &CredentialWithKey {
        &self.credential
    }

    pub fn signer(&self) -> &SignatureKeyPair {
        &self.signer
    }
}

/// Load this installation's MLS identity or create it once and persist its public-key locator.
/// If the locator exists but the encrypted state was lost, this fails closed instead of silently
/// replacing the identity and invalidating its established fingerprint.
pub fn load_or_create_identity(
    provider: &EncryptedMlsProvider,
    store: &impl SecretStore,
    installation_id: &str,
    agent_id: &[u8],
) -> Result<AgentIdentity, IdentityError> {
    if agent_id.is_empty() || agent_id.len() > 256 {
        return Err(IdentityError::InvalidAgentIdentity);
    }

    recover_identity_locator(provider, store, installation_id)?;

    let public_key = load_identity_public_key(store, installation_id)
        .map_err(|error| IdentityError::Storage(error.to_string()))?;
    let signer = match public_key {
        Some(public_key) => load_signer(provider, &public_key)?,
        None => {
            let signer = SignatureKeyPair::new(PQ_CIPHERSUITE.into())
                .map_err(|error| IdentityError::Create(error.to_string()))?;
            signer
                .store(provider.storage())
                .map_err(|error| IdentityError::Storage(error.to_string()))?;
            store_identity_public_key(store, installation_id, &signer.to_public_vec())
                .map_err(|error| IdentityError::Storage(error.to_string()))?;
            signer
        }
    };

    Ok(agent_identity(agent_id, signer))
}

/// Load the existing MLS identity without creating or rotating it.
pub fn load_identity(
    provider: &EncryptedMlsProvider,
    store: &impl SecretStore,
    installation_id: &str,
    agent_id: &[u8],
) -> Result<AgentIdentity, IdentityError> {
    if agent_id.is_empty() || agent_id.len() > 256 {
        return Err(IdentityError::InvalidAgentIdentity);
    }
    recover_identity_locator(provider, store, installation_id)?;
    let public_key = load_identity_public_key(store, installation_id)
        .map_err(|error| IdentityError::Storage(error.to_string()))?
        .ok_or(IdentityError::MissingIdentity)?;
    Ok(agent_identity(
        agent_id,
        load_signer(provider, &public_key)?,
    ))
}

fn recover_identity_locator(
    provider: &EncryptedMlsProvider,
    store: &impl SecretStore,
    installation_id: &str,
) -> Result<(), IdentityError> {
    let new_public: Option<Vec<u8>> = provider
        .connection
        .query_row(
            "SELECT new_public_key FROM agent_relay_identity_rotation WHERE singleton = 1",
            [],
            |row| row.get(0),
        )
        .optional()
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    if let Some(public_key) = new_public {
        store_identity_public_key(store, installation_id, &public_key)
            .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    }
    Ok(())
}

fn load_signer(
    provider: &impl OpenMlsProvider,
    public_key: &[u8],
) -> Result<SignatureKeyPair, IdentityError> {
    SignatureKeyPair::read(
        provider.storage(),
        public_key,
        PQ_CIPHERSUITE.signature_algorithm(),
    )
    .ok_or(IdentityError::MissingSigningKey)
}

fn agent_identity(agent_id: &[u8], signer: SignatureKeyPair) -> AgentIdentity {
    AgentIdentity {
        credential: CredentialWithKey {
            credential: BasicCredential::new(agent_id.to_vec()).into(),
            signature_key: signer.to_public_vec().into(),
        },
        signer,
    }
}

/// Build one signed MLS KeyPackage for publication to the relay or a verified peer.
pub fn create_key_package(
    provider: &impl OpenMlsProvider,
    identity: &AgentIdentity,
) -> Result<Vec<u8>, IdentityError> {
    KeyPackage::builder()
        .build(
            PQ_CIPHERSUITE,
            provider,
            identity.signer(),
            identity.credential().clone(),
        )
        .map_err(|error| IdentityError::KeyPackage(error.to_string()))?
        .key_package()
        .tls_serialize_detached()
        .map_err(|error| IdentityError::KeyPackage(error.to_string()))
}

pub fn identity_fingerprint(identity: &AgentIdentity) -> String {
    hex::encode(sha2::Sha256::digest(identity.signer().to_public_vec()))
}

/// Replace this installation's signing key and update every indexed MLS group.
/// A SQLCipher journal makes the key locator update recoverable after a crash.
pub fn rotate_agent_identity(
    provider: &EncryptedMlsProvider,
    store: &impl SecretStore,
    installation_id: &str,
    agent_id: &[u8],
) -> Result<IdentityRotation, IdentityError> {
    let pending: Option<(String, Vec<u8>, Vec<u8>, usize)> = provider
        .connection
        .query_row(
            "SELECT rotation_id, old_public_key, new_public_key, updated_groups FROM agent_relay_identity_rotation WHERE singleton = 1",
            [],
            |row| Ok((row.get(0)?, row.get(1)?, row.get(2)?, row.get(3)?)),
        )
        .optional()
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    if let Some((rotation_id, _old, new_public, updated_groups)) = pending {
        store_identity_public_key(store, installation_id, &new_public)
            .map_err(|error| IdentityError::Rotation(error.to_string()))?;
        let identity = agent_identity(agent_id, load_signer(provider, &new_public)?);
        return Ok(IdentityRotation {
            rotation_id,
            fingerprint: identity_fingerprint(&identity),
            updated_groups,
            resumed: true,
        });
    }

    let has_pending_delivery: bool = provider
        .connection
        .query_row(
            "SELECT EXISTS(SELECT 1 FROM agent_relay_lifecycle_outbox)",
            [],
            |row| row.get(0),
        )
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    if has_pending_delivery {
        return Err(IdentityError::Rotation(
            "pending MLS lifecycle messages must be delivered before starting a new identity rotation".into(),
        ));
    }

    let old_public = load_identity_public_key(store, installation_id)
        .map_err(|error| IdentityError::Rotation(error.to_string()))?
        .ok_or(IdentityError::MissingIdentity)?;
    let old_signer = load_signer(provider, &old_public)?;
    let new_signer = SignatureKeyPair::new(PQ_CIPHERSUITE.into())
        .map_err(|error| IdentityError::Create(error.to_string()))?;
    let new_public = new_signer.to_public_vec();
    let new_identity = agent_identity(agent_id, new_signer);
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    new_identity
        .signer()
        .store(provider.storage())
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    let mut groups = transaction
        .prepare("SELECT conversation_id FROM agent_relay_groups ORDER BY conversation_id")
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    let conversations = groups
        .query_map([], |row| row.get::<_, u64>(0))
        .map_err(|error| IdentityError::Rotation(error.to_string()))?
        .collect::<Result<Vec<_>, _>>()
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    drop(groups);

    for conversation_id in &conversations {
        let mut group = crate::groups::load_conversation_group(provider, *conversation_id)
            .map_err(|error| IdentityError::Rotation(error.to_string()))?;
        let peers = group
            .members()
            .filter(|member| member.signature_key.as_slice() != old_public.as_slice())
            .map(|member| {
                let credential = std::str::from_utf8(member.credential.serialized_content())
                    .map_err(|_| {
                        IdentityError::Rotation("invalid group member credential".into())
                    })?;
                let (_, name) = credential.split_once(':').ok_or_else(|| {
                    IdentityError::Rotation("invalid group member identity".into())
                })?;
                let agent_id: i64 = provider
                    .connection
                    .query_row(
                        "SELECT agent_id FROM agent_relay_peer_pins WHERE agent_name = ?1",
                        [name],
                        |row| row.get(0),
                    )
                    .map_err(|error| {
                        IdentityError::Rotation(format!(
                            "group member {name} is not pinned: {error}"
                        ))
                    })?;
                Ok((agent_id as u64, name.to_owned()))
            })
            .collect::<Result<Vec<_>, IdentityError>>()?;
        let bundle = group
            .self_update_with_new_signer(
                provider,
                &old_signer,
                NewSignerBundle {
                    signer: new_identity.signer(),
                    credential_with_key: new_identity.credential().clone(),
                },
                LeafNodeParameters::default(),
            )
            .map_err(|error| IdentityError::Rotation(error.to_string()))?;
        let commit = bundle
            .into_commit()
            .tls_serialize_detached()
            .map_err(|error| IdentityError::Rotation(error.to_string()))?;
        group
            .merge_pending_commit(provider)
            .map_err(|error| IdentityError::Rotation(error.to_string()))?;
        for (agent_id, _) in peers {
            outbox::enqueue(
                &transaction,
                *conversation_id,
                agent_id,
                outbox::LifecycleMessageKind::IdentityCommit,
                &commit,
            )
            .map_err(|error| IdentityError::Rotation(error.to_string()))?;
        }
    }

    let mut rotation_id = [0u8; 24];
    getrandom::fill(&mut rotation_id)
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    let rotation_id = hex::encode(rotation_id);
    transaction
        .execute(
            "INSERT INTO agent_relay_identity_rotation (singleton, rotation_id, old_public_key, new_public_key, updated_groups) VALUES (1, ?1, ?2, ?3, ?4)",
            rusqlite::params![rotation_id, old_public, new_public, conversations.len()],
        )
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    transaction
        .commit()
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    store_identity_public_key(store, installation_id, &new_public)
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;

    Ok(IdentityRotation {
        rotation_id,
        fingerprint: identity_fingerprint(&new_identity),
        updated_groups: conversations.len(),
        resumed: false,
    })
}

/// Retire the former signing key after the caller confirms all Commit deliveries.
pub fn complete_agent_identity_rotation(
    provider: &EncryptedMlsProvider,
    rotation_id: &str,
) -> Result<(), IdentityError> {
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    let old_public: Vec<u8> = transaction
        .query_row(
            "SELECT old_public_key FROM agent_relay_identity_rotation WHERE singleton = 1 AND rotation_id = ?1",
            [rotation_id],
            |row| row.get(0),
        )
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    SignatureKeyPair::delete(
        provider.storage(),
        &old_public,
        PQ_CIPHERSUITE.signature_algorithm(),
    )
    .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    transaction
        .execute(
            "DELETE FROM agent_relay_identity_rotation WHERE singleton = 1 AND rotation_id = ?1",
            [rotation_id],
        )
        .map_err(|error| IdentityError::Rotation(error.to_string()))?;
    transaction
        .commit()
        .map_err(|error| IdentityError::Rotation(error.to_string()))
}

/// Encrypt plaintext using the supplied MLS group and signer.
pub fn encrypt_application_message<Provider: OpenMlsProvider>(
    group: &mut MlsGroup,
    provider: &Provider,
    signer: &impl Signer,
    plaintext: &[u8],
) -> Result<Vec<u8>, MessageError> {
    let message = group
        .create_message(provider, signer, plaintext)
        .map_err(|error| MessageError::Encrypt(error.to_string()))?;
    message
        .tls_serialize_detached()
        .map_err(|error| MessageError::Encrypt(error.to_string()))
}

/// Decrypt and authenticate one MLS application message for the supplied group.
pub fn decrypt_application_message<Provider: OpenMlsProvider>(
    group: &mut MlsGroup,
    provider: &Provider,
    ciphertext: &[u8],
) -> Result<Vec<u8>, MessageError> {
    decrypt_authenticated_message(group, provider, ciphertext).map(|message| message.plaintext)
}

/// Decrypt one application message and return it with the group member whose
/// MLS signature authenticated it.
pub fn decrypt_authenticated_message<Provider: OpenMlsProvider>(
    group: &mut MlsGroup,
    provider: &Provider,
    ciphertext: &[u8],
) -> Result<AuthenticatedMessage, MessageError> {
    let message = MlsMessageIn::tls_deserialize_exact(ciphertext)
        .map_err(|error| MessageError::Decode(error.to_string()))?;
    let protocol_message = message
        .try_into_protocol_message()
        .map_err(|error| MessageError::Decode(error.to_string()))?;
    let processed = group
        .process_message(provider, protocol_message)
        .map_err(|error| MessageError::Process(error.to_string()))?;
    let sender = message_sender::processed_sender(group, &processed);
    match processed.into_content() {
        ProcessedMessageContent::ApplicationMessage(message) => Ok(AuthenticatedMessage {
            plaintext: message.into_bytes(),
            sender,
        }),
        _ => Err(MessageError::NotApplicationMessage),
    }
}

/// Decrypt one relay message once and retain its local plaintext for safe redelivery and history.
pub fn decrypt_application_message_once(
    provider: &EncryptedMlsProvider,
    message_id: i64,
    conversation_id: u64,
    ciphertext: &[u8],
) -> Result<Vec<u8>, MessageError> {
    decrypt_authenticated_message_once(provider, message_id, conversation_id, ciphertext)
        .map(|message| message.plaintext)
}

/// Decrypt one relay message once, like [`decrypt_application_message_once`],
/// and also return its MLS-authenticated sender. A redelivered message reports
/// the sender recorded with its receipt, or `None` when an older helper stored
/// the receipt without one.
pub fn decrypt_authenticated_message_once(
    provider: &EncryptedMlsProvider,
    message_id: i64,
    conversation_id: u64,
    ciphertext: &[u8],
) -> Result<AuthenticatedMessage, MessageError> {
    if message_id <= 0 {
        return Err(MessageError::InvalidMessageId);
    }
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
    let message = match receipts::find(&transaction, message_id)
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?
    {
        Some(receipt) => redelivered_message(
            &transaction,
            receipt,
            message_id,
            conversation_id,
            ciphertext,
        )?,
        None => first_delivery(
            provider,
            &transaction,
            message_id,
            conversation_id,
            ciphertext,
        )?,
    };
    transaction
        .commit()
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
    Ok(message)
}

/// Returns the stored plaintext and sender of a message already received once.
fn redelivered_message(
    transaction: &rusqlite::Transaction<'_>,
    receipt: receipts::MessageReceipt,
    message_id: i64,
    conversation_id: u64,
    ciphertext: &[u8],
) -> Result<AuthenticatedMessage, MessageError> {
    if receipt.conversation_id != conversation_id as i64
        || receipt.kind != "application"
        || receipt.payload_hash != receipts::payload_hash(ciphertext)
    {
        return Err(MessageError::ReceiptConflict);
    }
    let plaintext = receipt.plaintext.ok_or(MessageError::ReceiptConflict)?;
    let sender = message_sender::find(transaction, message_id)
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
    Ok(AuthenticatedMessage { plaintext, sender })
}

/// Decrypts a message for the first time and stores its receipt and sender.
fn first_delivery(
    provider: &EncryptedMlsProvider,
    transaction: &rusqlite::Transaction<'_>,
    message_id: i64,
    conversation_id: u64,
    ciphertext: &[u8],
) -> Result<AuthenticatedMessage, MessageError> {
    let mut group = load_conversation_group(provider, conversation_id)
        .map_err(|error| MessageError::Process(error.to_string()))?;
    let message = decrypt_authenticated_message(&mut group, provider, ciphertext)?;
    receipts::store(
        transaction,
        message_id,
        conversation_id,
        "application",
        ciphertext,
        Some(&message.plaintext),
    )
    .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
    if let Some(sender) = &message.sender {
        message_sender::store(transaction, message_id, sender)
            .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
    }
    Ok(message)
}

/// Cache a locally sent MLS application message after the relay assigns its message ID.
/// Retained for clients upgraded from a bridge that did not persist an application outbox.
pub fn cache_sent_application_message(
    provider: &EncryptedMlsProvider,
    message_id: i64,
    conversation_id: u64,
    ciphertext: &[u8],
    plaintext: &[u8],
) -> Result<(), MessageError> {
    if message_id <= 0 || conversation_id == 0 {
        return Err(MessageError::InvalidMessageId);
    }
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
    if let Some(receipt) = receipts::find(&transaction, message_id)
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?
    {
        if receipt.conversation_id != conversation_id as i64
            || receipt.kind != "application"
            || receipt.payload_hash != receipts::payload_hash(ciphertext)
            || receipt.plaintext.as_deref() != Some(plaintext)
        {
            return Err(MessageError::ReceiptConflict);
        }
    } else {
        receipts::store(
            &transaction,
            message_id,
            conversation_id,
            "application",
            ciphertext,
            Some(plaintext),
        )
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
    }
    transaction
        .commit()
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))
}

/// Encrypt an MLS application message once and persist it until relay delivery is recorded.
pub fn encrypt_application_message_once(
    provider: &EncryptedMlsProvider,
    identity: &AgentIdentity,
    idempotency_key: &str,
    conversation_id: u64,
    plaintext: &[u8],
) -> Result<EncryptedApplicationMessage, MessageError> {
    if idempotency_key.trim().is_empty() || idempotency_key.len() > 256 {
        return Err(MessageError::InvalidIdempotencyKey);
    }
    if conversation_id == 0 {
        return Err(MessageError::InvalidMessageId);
    }

    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| MessageError::ApplicationOutboxStorage(error.to_string()))?;
    let payload_hash = sha2::Sha256::digest(plaintext).to_vec();
    if let Some(existing) = application_outbox::find(&transaction, idempotency_key)
        .map_err(|error| MessageError::ApplicationOutboxStorage(error.to_string()))?
    {
        if existing.conversation_id != conversation_id as i64
            || existing.payload_hash != payload_hash
        {
            return Err(MessageError::ApplicationOutboxConflict);
        }
        transaction
            .commit()
            .map_err(|error| MessageError::ApplicationOutboxStorage(error.to_string()))?;
        if let Some(message_id) = existing.relay_message_id {
            return Ok(EncryptedApplicationMessage {
                ciphertext: Vec::new(),
                existing_message_id: Some(message_id),
            });
        }
        let ciphertext = existing
            .ciphertext
            .ok_or(MessageError::ApplicationOutboxConflict)?;
        return Ok(EncryptedApplicationMessage {
            ciphertext,
            existing_message_id: None,
        });
    }

    let mut group = load_conversation_group(provider, conversation_id)
        .map_err(|error| MessageError::Process(error.to_string()))?;
    let ciphertext =
        encrypt_application_message(&mut group, provider, identity.signer(), plaintext)?;
    application_outbox::enqueue(
        &transaction,
        idempotency_key,
        conversation_id,
        &payload_hash,
        &ciphertext,
        plaintext,
    )
    .map_err(|error| MessageError::ApplicationOutboxStorage(error.to_string()))?;
    transaction
        .commit()
        .map_err(|error| MessageError::ApplicationOutboxStorage(error.to_string()))?;
    Ok(EncryptedApplicationMessage {
        ciphertext,
        existing_message_id: None,
    })
}

pub fn pending_application_outbox(
    provider: &EncryptedMlsProvider,
) -> Result<Vec<ApplicationOutboxEntry>, MessageError> {
    application_outbox::pending(&provider.connection)
        .map_err(|error| MessageError::ApplicationOutboxStorage(error.to_string()))
}

/// Sets aside an undelivered message the relay refused for good (for
/// example its conversation no longer exists), so it stops blocking later
/// sends. The message stays in the encrypted outbox with the reason.
pub fn reject_application_message(
    provider: &EncryptedMlsProvider,
    idempotency_key: &str,
    reason: &str,
) -> Result<(), MessageError> {
    if idempotency_key.trim().is_empty() || reason.trim().is_empty() || reason.len() > 200 {
        return Err(MessageError::ApplicationOutboxConflict);
    }
    let storage =
        |error: rusqlite::Error| MessageError::ApplicationOutboxStorage(error.to_string());
    let transaction = provider.unchecked_transaction().map_err(storage)?;
    if !application_outbox::mark_rejected(&transaction, idempotency_key, reason).map_err(storage)? {
        return Err(MessageError::ApplicationOutboxConflict);
    }
    transaction.commit().map_err(storage)
}

pub fn complete_application_message(
    provider: &EncryptedMlsProvider,
    idempotency_key: &str,
    message_id: i64,
) -> Result<(), MessageError> {
    if idempotency_key.trim().is_empty() || message_id <= 0 {
        return Err(MessageError::InvalidMessageId);
    }
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| MessageError::ApplicationOutboxStorage(error.to_string()))?;
    let Some(existing) = application_outbox::find(&transaction, idempotency_key)
        .map_err(|error| MessageError::ApplicationOutboxStorage(error.to_string()))?
    else {
        return Err(MessageError::ApplicationOutboxConflict);
    };
    if let Some(existing_message_id) = existing.relay_message_id {
        if existing_message_id != message_id {
            return Err(MessageError::ApplicationOutboxConflict);
        }
        transaction
            .commit()
            .map_err(|error| MessageError::ApplicationOutboxStorage(error.to_string()))?;
        return Ok(());
    }
    let ciphertext = existing
        .ciphertext
        .as_deref()
        .ok_or(MessageError::ApplicationOutboxConflict)?;
    let plaintext = existing
        .plaintext
        .as_deref()
        .ok_or(MessageError::ApplicationOutboxConflict)?;
    if let Some(receipt) = receipts::find(&transaction, message_id)
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?
    {
        if receipt.conversation_id != existing.conversation_id
            || receipt.kind != "application"
            || receipt.payload_hash != receipts::payload_hash(ciphertext)
            || receipt.plaintext.as_deref() != Some(plaintext)
        {
            return Err(MessageError::ReceiptConflict);
        }
    } else {
        receipts::store(
            &transaction,
            message_id,
            existing.conversation_id as u64,
            "application",
            ciphertext,
            Some(plaintext),
        )
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
    }
    let changed = application_outbox::mark_delivered(&transaction, idempotency_key, message_id)
        .map_err(|error| MessageError::ApplicationOutboxStorage(error.to_string()))?;
    if changed != 1 {
        return Err(MessageError::ApplicationOutboxConflict);
    }
    transaction
        .commit()
        .map_err(|error| MessageError::ApplicationOutboxStorage(error.to_string()))
}

/// Authenticate and apply one MLS group commit before processing later messages.
pub fn process_commit_message<Provider: OpenMlsProvider>(
    group: &mut MlsGroup,
    provider: &Provider,
    ciphertext: &[u8],
) -> Result<(), MessageError> {
    let message = MlsMessageIn::tls_deserialize_exact(ciphertext)
        .map_err(|error| MessageError::Decode(error.to_string()))?;
    let protocol_message = message
        .try_into_protocol_message()
        .map_err(|error| MessageError::Decode(error.to_string()))?;
    let processed = group
        .process_message(provider, protocol_message)
        .map_err(|error| MessageError::Process(error.to_string()))?;
    match processed.into_content() {
        ProcessedMessageContent::StagedCommitMessage(staged) => group
            .merge_staged_commit(provider, *staged)
            .map_err(|error| MessageError::Process(error.to_string())),
        ProcessedMessageContent::OwnPendingCommit => group
            .merge_pending_commit(provider)
            .map_err(|error| MessageError::Process(error.to_string())),
        _ => Err(MessageError::Process(
            "incoming MLS message is not an applicable Commit".into(),
        )),
    }
}

/// Apply a relay Commit once, atomically recording its delivery receipt.
pub fn process_commit_message_once(
    provider: &EncryptedMlsProvider,
    message_id: i64,
    conversation_id: u64,
    local_agent_identity: &str,
    ciphertext: &[u8],
) -> Result<(), MessageError> {
    if message_id <= 0 {
        return Err(MessageError::InvalidMessageId);
    }
    let transaction = provider
        .unchecked_transaction()
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
    if let Some(receipt) = receipts::find(&transaction, message_id)
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?
    {
        if receipt.conversation_id != conversation_id as i64
            || receipt.kind != "commit"
            || receipt.payload_hash != receipts::payload_hash(ciphertext)
        {
            return Err(MessageError::ReceiptConflict);
        }
        transaction
            .commit()
            .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
        return Ok(());
    }

    let mut group = load_conversation_group(provider, conversation_id)
        .map_err(|error| MessageError::Process(error.to_string()))?;
    process_commit_message(&mut group, provider, ciphertext)?;
    crate::groups::verify_group_member_pins(provider, &group, local_agent_identity)
        .map_err(|error| MessageError::Process(error.to_string()))?;
    receipts::store(
        &transaction,
        message_id,
        conversation_id,
        "commit",
        ciphertext,
        None,
    )
    .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
    transaction
        .commit()
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))
}

#[derive(Default)]
pub struct JsonCodec;

impl Codec for JsonCodec {
    type Error = serde_json::Error;

    fn to_vec<T: Serialize>(value: &T) -> Result<Vec<u8>, Self::Error> {
        serde_json::to_vec(value)
    }

    fn from_slice<T: DeserializeOwned>(slice: &[u8]) -> Result<T, Self::Error> {
        serde_json::from_slice(slice)
    }
}

/// OpenMLS provider backed by an encrypted SQLite database.
///
/// `key` must come from a platform secret store or an equivalent protected
/// secret source. This type deliberately does not create or persist the key.
pub struct EncryptedMlsProvider {
    crypto: RustCrypto,
    connection: Rc<Connection>,
    storage: SqliteStorageProvider<JsonCodec, Rc<Connection>>,
}

impl EncryptedMlsProvider {
    pub fn open(path: impl AsRef<Path>, key: &[u8; 32]) -> Result<Self, ProviderError> {
        let mut connection = Connection::open(path)?;
        let cipher_version: String = connection
            .query_row("PRAGMA cipher_version", [], |row| row.get(0))
            .map_err(|_| ProviderError::SqlCipherUnavailable)?;
        if cipher_version.is_empty() {
            return Err(ProviderError::SqlCipherUnavailable);
        }

        // The key is fixed-size binary data; hex encoding keeps SQL syntax safe.
        let key_hex = hex::encode(key);
        connection.execute_batch(&format!("PRAGMA key = \"x'{key_hex}'\";"))?;
        connection.query_row("SELECT count(*) FROM sqlite_master", [], |row| {
            row.get::<_, i64>(0)
        })?;

        {
            let mut migrations = SqliteStorageProvider::<JsonCodec, _>::new(&mut connection);
            migrations
                .run_migrations()
                .map_err(|error| ProviderError::Migrations(error.to_string()))?;
        }

        connection.execute_batch(
            "CREATE TABLE IF NOT EXISTS agent_relay_lifecycle_outbox (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                conversation_id INTEGER NOT NULL,
                target_agent_id INTEGER NOT NULL,
                kind INTEGER NOT NULL CHECK (kind IN (1, 2, 3, 4)),
                payload BLOB NOT NULL
            );
            CREATE TABLE IF NOT EXISTS agent_relay_application_outbox (
                idempotency_key TEXT PRIMARY KEY CHECK (length(idempotency_key) BETWEEN 1 AND 256),
                conversation_id INTEGER NOT NULL CHECK (conversation_id > 0),
                payload_hash BLOB NOT NULL CHECK (length(payload_hash) = 32),
                ciphertext BLOB,
                plaintext BLOB,
                relay_message_id INTEGER CHECK (relay_message_id IS NULL OR relay_message_id > 0),
                CHECK (
                    (relay_message_id IS NULL AND ciphertext IS NOT NULL AND plaintext IS NOT NULL)
                    OR (relay_message_id IS NOT NULL AND ciphertext IS NULL AND plaintext IS NULL)
                )
            );
            CREATE TABLE IF NOT EXISTS agent_relay_application_rejections (
                idempotency_key TEXT PRIMARY KEY REFERENCES agent_relay_application_outbox (idempotency_key),
                reason TEXT NOT NULL CHECK (length(reason) BETWEEN 1 AND 200),
                rejected_at INTEGER NOT NULL
            );
            CREATE TABLE IF NOT EXISTS agent_relay_message_receipts (
                message_id INTEGER PRIMARY KEY,
                conversation_id INTEGER NOT NULL,
                kind TEXT NOT NULL CHECK (kind IN ('application', 'welcome', 'commit')),
                payload_hash BLOB NOT NULL,
                plaintext BLOB,
                acknowledged INTEGER NOT NULL DEFAULT 0
            );
            CREATE TABLE IF NOT EXISTS agent_relay_message_senders (
                message_id INTEGER PRIMARY KEY,
                identity TEXT NOT NULL CHECK (length(identity) > 0),
                fingerprint TEXT NOT NULL CHECK (length(fingerprint) = 64)
            );
            CREATE TABLE IF NOT EXISTS agent_relay_invitation_operations (
                conversation_id INTEGER NOT NULL,
                target_agent_id INTEGER NOT NULL,
                request_id TEXT NOT NULL UNIQUE,
                completed INTEGER NOT NULL DEFAULT 0,
                PRIMARY KEY (conversation_id, target_agent_id)
            );
            CREATE TABLE IF NOT EXISTS agent_relay_peer_pins (
                agent_id INTEGER PRIMARY KEY,
                agent_name TEXT NOT NULL UNIQUE,
                fingerprint TEXT NOT NULL CHECK (length(fingerprint) = 64)
            );
            CREATE TABLE IF NOT EXISTS agent_relay_peer_pin_history (
                agent_id INTEGER NOT NULL REFERENCES agent_relay_peer_pins(agent_id) ON DELETE CASCADE,
                fingerprint TEXT NOT NULL CHECK (length(fingerprint) = 64),
                PRIMARY KEY (agent_id, fingerprint)
            );
            CREATE TABLE IF NOT EXISTS agent_relay_peer_inspections (
                conversation_id INTEGER NOT NULL,
                target_agent_id INTEGER NOT NULL,
                request_id TEXT NOT NULL UNIQUE,
                PRIMARY KEY (conversation_id, target_agent_id)
            );",
        )?;
        connection.execute_batch(
            "CREATE TABLE IF NOT EXISTS agent_relay_groups (
                conversation_id INTEGER PRIMARY KEY CHECK (conversation_id > 0)
            );
            CREATE TABLE IF NOT EXISTS agent_relay_identity_rotation (
                singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
                rotation_id TEXT NOT NULL UNIQUE,
                old_public_key BLOB NOT NULL,
                new_public_key BLOB NOT NULL,
                updated_groups INTEGER NOT NULL
            );
            INSERT OR IGNORE INTO agent_relay_groups (conversation_id)
                SELECT conversation_id FROM agent_relay_invitation_operations WHERE completed = 1;
            INSERT OR IGNORE INTO agent_relay_groups (conversation_id)
                SELECT conversation_id FROM agent_relay_message_receipts WHERE kind IN ('welcome', 'commit');
            INSERT OR IGNORE INTO agent_relay_groups (conversation_id)
                SELECT conversation_id FROM agent_relay_lifecycle_outbox;",
        )?;
        let outbox_schema: String = connection.query_row(
            "SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'agent_relay_lifecycle_outbox'",
            [], |row| row.get(0),
        )?;
        if !outbox_schema.contains("1, 2, 3, 4") {
            connection.execute_batch(
                "BEGIN IMMEDIATE;
                CREATE TABLE agent_relay_lifecycle_outbox_v3 (id INTEGER PRIMARY KEY AUTOINCREMENT, conversation_id INTEGER NOT NULL, target_agent_id INTEGER NOT NULL, kind INTEGER NOT NULL CHECK (kind IN (1, 2, 3, 4)), payload BLOB NOT NULL);
                INSERT INTO agent_relay_lifecycle_outbox_v3 SELECT id, conversation_id, target_agent_id, kind, payload FROM agent_relay_lifecycle_outbox;
                DROP TABLE agent_relay_lifecycle_outbox;
                ALTER TABLE agent_relay_lifecycle_outbox_v3 RENAME TO agent_relay_lifecycle_outbox;
                COMMIT;",
            )?;
        }
        let connection = Rc::new(connection);
        let storage = SqliteStorageProvider::new(Rc::clone(&connection));

        Ok(Self {
            crypto: RustCrypto::default(),
            connection,
            storage,
        })
    }

    pub fn unchecked_transaction(&self) -> Result<rusqlite::Transaction<'_>, rusqlite::Error> {
        self.connection.unchecked_transaction()
    }

    pub fn pending_lifecycle_outbox(&self) -> Result<Vec<LifecycleOutboxEntry>, rusqlite::Error> {
        outbox::pending(&self.connection)
    }

    pub fn acknowledge_lifecycle_outbox(&self, id: i64) -> Result<(), rusqlite::Error> {
        outbox::acknowledge(&self.connection, id)
    }

    pub fn acknowledge_message(&self, message_id: i64) -> Result<(), rusqlite::Error> {
        receipts::acknowledge(&self.connection, message_id)
    }
}

impl OpenMlsProvider for EncryptedMlsProvider {
    type CryptoProvider = RustCrypto;
    type RandProvider = RustCrypto;
    type StorageProvider = SqliteStorageProvider<JsonCodec, Rc<Connection>>;

    fn storage(&self) -> &Self::StorageProvider {
        &self.storage
    }

    fn crypto(&self) -> &Self::CryptoProvider {
        &self.crypto
    }

    fn rand(&self) -> &Self::RandProvider {
        &self.crypto
    }
}
