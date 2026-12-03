//! End-to-end message protection for local agent clients.
//!
//! MLS operations are intended to run on the agent host. The relay transports
//! opaque MLS envelopes separately; its legacy message path remains plaintext.

use std::path::Path;

use openmls::prelude::*;
use openmls_rust_crypto::RustCrypto;
use openmls_sqlite_storage::{Codec, SqliteStorageProvider};
use openmls_traits::{OpenMlsProvider, signatures::Signer};
use rusqlite::Connection;
use serde::{Serialize, de::DeserializeOwned};
use tls_codec::{Deserialize, Serialize as TlsSerialize};

mod secrets;

pub use secrets::{
    SecretStore, StorageKeyError, SystemSecretStore, load_storage_key, provision_storage_key,
};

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
    storage: SqliteStorageProvider<JsonCodec, Connection>,
}

impl EncryptedMlsProvider {
    pub fn open(path: impl AsRef<Path>, key: &[u8; 32]) -> Result<Self, ProviderError> {
        let connection = Connection::open(path)?;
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

        let mut storage = SqliteStorageProvider::<JsonCodec, _>::new(connection);
        storage
            .run_migrations()
            .map_err(|error| ProviderError::Migrations(error.to_string()))?;

        Ok(Self {
            crypto: RustCrypto::default(),
            storage,
        })
    }
}

impl OpenMlsProvider for EncryptedMlsProvider {
    type CryptoProvider = RustCrypto;
    type RandProvider = RustCrypto;
    type StorageProvider = SqliteStorageProvider<JsonCodec, Connection>;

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
