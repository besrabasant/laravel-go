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
use rusqlite::Connection;
use serde::{Serialize, de::DeserializeOwned};
use sha2::Digest;
use tls_codec::{Deserialize, Serialize as TlsSerialize};

mod groups;
mod outbox;
mod receipts;
mod secrets;

pub use groups::{
    GroupError, InvitationOperation, PeerInspectionOperation, PendingInvitation,
    add_member_to_group, complete_peer_inspection, conversation_group_id, create_group_invitation,
    create_group_invitation_once, create_group_member_removal, create_group_with_member,
    join_group_from_welcome, join_group_from_welcome_once, load_conversation_group,
    peer_fingerprint, pending_group_invitations, pin_peer_identity, prepare_group_invitation,
    prepare_peer_inspection, rotate_peer_identity_pin,
};
pub use outbox::LifecycleOutboxEntry;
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
    provider: &impl OpenMlsProvider,
    store: &impl SecretStore,
    installation_id: &str,
    agent_id: &[u8],
) -> Result<AgentIdentity, IdentityError> {
    if agent_id.is_empty() || agent_id.len() > 256 {
        return Err(IdentityError::InvalidAgentIdentity);
    }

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
    provider: &impl OpenMlsProvider,
    store: &impl SecretStore,
    installation_id: &str,
    agent_id: &[u8],
) -> Result<AgentIdentity, IdentityError> {
    if agent_id.is_empty() || agent_id.len() > 256 {
        return Err(IdentityError::InvalidAgentIdentity);
    }
    let public_key = load_identity_public_key(store, installation_id)
        .map_err(|error| IdentityError::Storage(error.to_string()))?
        .ok_or(IdentityError::MissingIdentity)?;
    Ok(agent_identity(
        agent_id,
        load_signer(provider, &public_key)?,
    ))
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
    let message = MlsMessageIn::tls_deserialize_exact(ciphertext)
        .map_err(|error| MessageError::Decode(error.to_string()))?;
    let protocol_message = message
        .try_into_protocol_message()
        .map_err(|error| MessageError::Decode(error.to_string()))?;
    let processed = group
        .process_message(provider, protocol_message)
        .map_err(|error| MessageError::Process(error.to_string()))?;

    match processed.into_content() {
        ProcessedMessageContent::ApplicationMessage(message) => Ok(message.into_bytes()),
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
            || receipt.kind != "application"
            || receipt.payload_hash != receipts::payload_hash(ciphertext)
        {
            return Err(MessageError::ReceiptConflict);
        }
        let plaintext = receipt.plaintext.ok_or(MessageError::ReceiptConflict)?;
        transaction
            .commit()
            .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
        return Ok(plaintext);
    }

    let mut group = load_conversation_group(provider, conversation_id)
        .map_err(|error| MessageError::Process(error.to_string()))?;
    let plaintext = decrypt_application_message(&mut group, provider, ciphertext)?;
    receipts::store(
        &transaction,
        message_id,
        conversation_id,
        "application",
        ciphertext,
        Some(&plaintext),
    )
    .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
    transaction
        .commit()
        .map_err(|error| MessageError::ReceiptStorage(error.to_string()))?;
    Ok(plaintext)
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
                kind INTEGER NOT NULL CHECK (kind IN (1, 2, 3)),
                payload BLOB NOT NULL
            );
            CREATE TABLE IF NOT EXISTS agent_relay_message_receipts (
                message_id INTEGER PRIMARY KEY,
                conversation_id INTEGER NOT NULL,
                kind TEXT NOT NULL CHECK (kind IN ('application', 'welcome', 'commit')),
                payload_hash BLOB NOT NULL,
                plaintext BLOB,
                acknowledged INTEGER NOT NULL DEFAULT 0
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
        let outbox_schema: String = connection.query_row(
            "SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'agent_relay_lifecycle_outbox'",
            [], |row| row.get(0),
        )?;
        if !outbox_schema.contains("1, 2, 3") {
            connection.execute_batch(
                "BEGIN IMMEDIATE;
                CREATE TABLE agent_relay_lifecycle_outbox_v2 (id INTEGER PRIMARY KEY AUTOINCREMENT, conversation_id INTEGER NOT NULL, target_agent_id INTEGER NOT NULL, kind INTEGER NOT NULL CHECK (kind IN (1, 2, 3)), payload BLOB NOT NULL);
                INSERT INTO agent_relay_lifecycle_outbox_v2 SELECT id, conversation_id, target_agent_id, kind, payload FROM agent_relay_lifecycle_outbox;
                DROP TABLE agent_relay_lifecycle_outbox;
                ALTER TABLE agent_relay_lifecycle_outbox_v2 RENAME TO agent_relay_lifecycle_outbox;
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
