// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! Builds a restartable two-agent fixture with an expired signed KeyPackage.

use agent_relay_crypto::{
    AgentIdentity, EncryptedMlsProvider, GroupError, PQ_CIPHERSUITE, SecretStore,
    create_group_invitation_once, pending_group_invitations, prepare_group_invitation,
};
use openmls::prelude::*;
use openmls_traits::OpenMlsProvider;
use std::{collections::HashMap, sync::Mutex};
use tempfile::TempDir;
use tls_codec::Serialize;

/// Stores MLS storage keys as a test-only substitute for the platform credential store.
#[derive(Default)]
pub(crate) struct MemorySecretStore(Mutex<HashMap<String, Vec<u8>>>);

/// Identifies persisted agent state for an invitation restart scenario.
pub(crate) struct OfflineInvitationScenario {
    /// Keeps the inviter SQLCipher database available after its process is dropped.
    pub(crate) inviter_directory: TempDir,
    /// Keeps the offline invitee SQLCipher database available after its process is dropped.
    pub(crate) invitee_directory: TempDir,
    /// Retains the inviter's credential-store key locator across test restarts.
    pub(crate) inviter_secrets: MemorySecretStore,
    /// Retains the invitee's credential-store key locator across test restarts.
    pub(crate) invitee_secrets: MemorySecretStore,
    /// Preserves the request id created before the expired package is rejected.
    pub(crate) request_id: String,
}

/// prepare_expired_invitation persists intent, rejects the expired package, and closes both agents.
pub(crate) fn prepare_expired_invitation() -> OfflineInvitationScenario {
    let mut scenario = new_offline_invitation_scenario();
    let (inviter, invitee, alice, bob) = open_invitation_agents(&scenario);
    let request = prepare_group_invitation(&inviter, 501, 2).expect("persist invite request");
    reject_expired_package(&inviter, &alice, &bob, &request.request_id);
    assert_pending_invitation(&inviter, &request.request_id);
    scenario.request_id = request.request_id;
    drop((inviter, invitee, alice, bob));
    scenario
}

/// open_invitation_agents reopens both SQLCipher states and loads their stable signing identities.
pub(crate) fn open_invitation_agents(
    scenario: &OfflineInvitationScenario,
) -> (
    EncryptedMlsProvider,
    EncryptedMlsProvider,
    AgentIdentity,
    AgentIdentity,
) {
    let inviter = open_inviter(scenario);
    let invitee = open_invitee(scenario);
    let alice = load_inviter_identity(scenario, &inviter);
    let bob = load_invitee_identity(scenario, &invitee);
    (inviter, invitee, alice, bob)
}

/// new_offline_invitation_scenario provisions isolated encrypted databases and key stores.
fn new_offline_invitation_scenario() -> OfflineInvitationScenario {
    OfflineInvitationScenario {
        inviter_directory: tempfile::tempdir().expect("create inviter state"),
        invitee_directory: tempfile::tempdir().expect("create invitee state"),
        inviter_secrets: MemorySecretStore::default(),
        invitee_secrets: MemorySecretStore::default(),
        request_id: String::new(),
    }
}

/// open_inviter opens the persistent inviter database with its original encryption key.
fn open_inviter(scenario: &OfflineInvitationScenario) -> EncryptedMlsProvider {
    EncryptedMlsProvider::open(
        scenario.inviter_directory.path().join("mls.sqlite3"),
        &[0x51; 32],
    )
    .expect("open inviter state")
}

/// open_invitee opens the persistent offline recipient database with its original encryption key.
fn open_invitee(scenario: &OfflineInvitationScenario) -> EncryptedMlsProvider {
    EncryptedMlsProvider::open(
        scenario.invitee_directory.path().join("mls.sqlite3"),
        &[0x52; 32],
    )
    .expect("open invitee state")
}

/// load_inviter_identity restores Alice's host-local signing identity from encrypted provider state.
fn load_inviter_identity(
    scenario: &OfflineInvitationScenario,
    provider: &EncryptedMlsProvider,
) -> AgentIdentity {
    agent_relay_crypto::load_or_create_identity(
        provider,
        &scenario.inviter_secrets,
        "alice",
        b"codex:Alice",
    )
    .expect("load Alice identity")
}

/// load_invitee_identity restores Bob's host-local signing identity after the simulated absence.
fn load_invitee_identity(
    scenario: &OfflineInvitationScenario,
    provider: &EncryptedMlsProvider,
) -> AgentIdentity {
    agent_relay_crypto::load_or_create_identity(
        provider,
        &scenario.invitee_secrets,
        "bob",
        b"claude:Bob",
    )
    .expect("load Bob identity")
}

/// reject_expired_package proves the stale signed package cannot mutate group state.
fn reject_expired_package(
    inviter: &EncryptedMlsProvider,
    alice: &AgentIdentity,
    bob: &AgentIdentity,
    request_id: &str,
) {
    let package = expired_key_package(inviter, bob);
    let result =
        create_group_invitation_once(inviter, alice, 501, 2, request_id, Some("Bob"), &package);
    assert_expired_package_rejected(inviter, result);
}

/// expired_key_package creates a signed fixture whose MLS lifetime ended at Unix time two.
fn expired_key_package(provider: &impl OpenMlsProvider, identity: &AgentIdentity) -> Vec<u8> {
    KeyPackage::builder()
        .key_package_lifetime(Lifetime::init(1, 2))
        .build(
            PQ_CIPHERSUITE,
            provider,
            identity.signer(),
            identity.credential().clone(),
        )
        .expect("build expired signed KeyPackage")
        .key_package()
        .tls_serialize_detached()
        .expect("serialize expired KeyPackage")
}

/// assert_expired_package_rejected checks the exact expiry failure and unchanged group state.
fn assert_expired_package_rejected(
    inviter: &EncryptedMlsProvider,
    result: Result<bool, agent_relay_crypto::GroupError>,
) {
    let error = result.expect_err("expired KeyPackage unexpectedly joined the MLS group");
    assert!(
        format!("{error:?}")
            .to_lowercase()
            .contains("lifetime is in the past")
    );
    assert!(matches!(
        agent_relay_crypto::load_conversation_group(inviter, 501),
        Err(GroupError::GroupNotFound)
    ));
}

/// assert_pending_invitation checks the same durable request remains eligible after expiry.
fn assert_pending_invitation(provider: &EncryptedMlsProvider, request_id: &str) {
    let pending = pending_group_invitations(provider).expect("read durable invitation journal");
    assert_eq!(pending.len(), 1);
    assert_eq!(pending[0].request_id, request_id);
}

/// MemorySecretStore implements the credential-store boundary for isolated integration tests.
impl SecretStore for MemorySecretStore {
    /// get returns a copy of the test key locator without exposing map storage.
    fn get(&self, installation_id: &str) -> Result<Option<Vec<u8>>, String> {
        Ok(self
            .0
            .lock()
            .map_err(|error| error.to_string())?
            .get(installation_id)
            .cloned())
    }

    /// set persists a copy of a test key locator under its installation id.
    fn set(&self, installation_id: &str, secret: &[u8]) -> Result<(), String> {
        self.0
            .lock()
            .map_err(|error| error.to_string())?
            .insert(installation_id.to_owned(), secret.to_vec());
        Ok(())
    }
}
