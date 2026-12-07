// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Signal-specific OS credential namespace for encrypted client storage.

use keyring::Entry;
use std::path::Path;

use crate::{SignalStoreError, SqlCipherSignalStore, open_signal_store_with_secret_store};
use agent_relay_storage_key::SecretStore;

/// Separates Signal database keys from MLS and relay-token credentials.
const SIGNAL_CREDENTIAL_SERVICE: &str = "com.agent-relay.signal-storage-key";

/// Uses the host operating system's credential manager for Signal SQLCipher keys.
#[derive(Default)]
pub struct SignalSystemSecretStore;

impl SecretStore for SignalSystemSecretStore {
    /// Retrieves this installation's key without returning another protocol's secret.
    fn get(&self, installation_id: &str) -> Result<Option<Vec<u8>>, String> {
        read_signal_secret(installation_id)
    }

    /// Stores this installation's key in the Signal-only credential namespace.
    fn set(&self, installation_id: &str, secret: &[u8]) -> Result<(), String> {
        write_signal_secret(installation_id, secret)
    }
}

/// Opens a Signal store using a stable key protected by the system credential manager.
pub fn open_signal_store_with_system_credentials(
    path: impl AsRef<Path>,
    installation_id: &str,
    registration_id: u32,
) -> Result<SqlCipherSignalStore, SignalStoreError> {
    open_signal_store_with_secret_store(
        path,
        installation_id,
        registration_id,
        &SignalSystemSecretStore,
    )
}

/// Reads one account from the Signal-specific credential service.
fn read_signal_secret(installation_id: &str) -> Result<Option<Vec<u8>>, String> {
    let entry = Entry::new(SIGNAL_CREDENTIAL_SERVICE, installation_id)
        .map_err(|error| error.to_string())?;
    match entry.get_secret() {
        Ok(secret) => Ok(Some(secret)),
        Err(keyring::Error::NoEntry) => Ok(None),
        Err(error) => Err(error.to_string()),
    }
}

/// Writes one account to the Signal-specific credential service.
fn write_signal_secret(installation_id: &str, secret: &[u8]) -> Result<(), String> {
    Entry::new(SIGNAL_CREDENTIAL_SERVICE, installation_id)
        .and_then(|entry| entry.set_secret(secret))
        .map_err(|error| error.to_string())
}
