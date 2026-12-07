// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! Local MLS roster used by the bridge to allow working-session forks only
//! in direct conversations.

use agent_relay_crypto::{
    AgentIdentity, EncryptedMlsProvider, GroupError, SecretStore, add_member_to_group,
    conversation_group_id, create_group_with_member, create_key_package, group_member_identities,
    load_or_create_identity,
};
use openmls::prelude::MlsGroup;
use std::{collections::HashMap, sync::Mutex};

/// In-memory secret store so tests never touch the OS credential service.
#[derive(Default)]
struct MemorySecretStore(Mutex<HashMap<String, Vec<u8>>>);

impl SecretStore for MemorySecretStore {
    fn get(&self, installation_id: &str) -> Result<Option<Vec<u8>>, String> {
        Ok(self
            .0
            .lock()
            .expect("lock secret store")
            .get(installation_id)
            .cloned())
    }

    fn set(&self, installation_id: &str, secret: &[u8]) -> Result<(), String> {
        self.0
            .lock()
            .expect("lock secret store")
            .insert(installation_id.to_owned(), secret.to_vec());
        Ok(())
    }
}

/// One test agent: its encrypted provider, identity, and storage directory.
struct TestAgent {
    provider: EncryptedMlsProvider,
    identity: AgentIdentity,
    _directory: tempfile::TempDir,
}

/// Creates an agent whose MLS credential is `credential`.
fn test_agent(credential: &str, key: u8) -> TestAgent {
    let directory = tempfile::tempdir().expect("create storage directory");
    let provider = EncryptedMlsProvider::open(directory.path().join("mls.sqlite3"), &[key; 32])
        .expect("open encrypted state");
    let identity = load_or_create_identity(
        &provider,
        &MemorySecretStore::default(),
        &format!("installation-{key}"),
        credential.as_bytes(),
    )
    .expect("create MLS identity");
    TestAgent {
        provider,
        identity,
        _directory: directory,
    }
}

/// Creates conversation 9 as a direct group of Alice and Bob, from Alice.
fn direct_group(alice: &TestAgent, bob: &TestAgent) -> MlsGroup {
    let bob_package = create_key_package(&bob.provider, &bob.identity).expect("Bob KeyPackage");
    let (group, _) = create_group_with_member(
        &alice.provider,
        &alice.identity,
        conversation_group_id(9),
        &bob_package,
    )
    .expect("create direct group");
    group
}

/// Adds `member` to Alice's group, as a third member in this test.
fn add_member(alice: &TestAgent, group: &mut MlsGroup, member: &TestAgent) {
    let package = create_key_package(&member.provider, &member.identity).expect("KeyPackage");
    add_member_to_group(&alice.provider, &alice.identity, group, &package).expect("add member");
}

/// A direct group lists both members; adding a third member is visible, and
/// an unknown conversation fails instead of returning an empty roster.
#[test]
fn roster_lists_local_group_members_and_fails_closed() {
    let alice = test_agent("claude:alice", 0x11);
    let mut group = direct_group(&alice, &test_agent("codex:bob", 0x22));
    let roster = group_member_identities(&alice.provider, 9).expect("roster");
    assert_eq!(roster, ["claude:alice", "codex:bob"]);
    add_member(&alice, &mut group, &test_agent("antigravity:carol", 0x33));
    let roster = group_member_identities(&alice.provider, 9).expect("roster");
    assert_eq!(roster.len(), 3);
    let unknown = group_member_identities(&alice.provider, 10);
    assert!(matches!(unknown, Err(GroupError::GroupNotFound)));
}
