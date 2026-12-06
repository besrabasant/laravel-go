// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! Applies a replacement invitation and verifies an encrypted message after recovery.

use super::expired_invitation_fixture::{OfflineInvitationScenario, open_invitation_agents};
use agent_relay_crypto::{
    AgentIdentity, EncryptedMlsProvider, create_group_invitation_once, create_key_package,
    decrypt_application_message, encrypt_application_message, join_group_from_welcome_once,
    load_conversation_group, peer_fingerprint, pin_peer_identity, prepare_group_invitation,
};

/// verify_expired_invitation_recovery reuses the durable request and decrypts after Welcome processing.
pub(crate) fn verify_expired_invitation_recovery(scenario: &OfflineInvitationScenario) {
    let (inviter, invitee, alice, bob) = open_invitation_agents(scenario);
    assert_same_request_id(&inviter, scenario);
    let welcome = create_replacement_invitation(&inviter, &invitee, &alice, &bob, scenario);
    join_recovered_invitee(&invitee, &welcome);
    assert_recovered_application_message(&inviter, &invitee, &alice);
}

/// assert_same_request_id rejects allocating a new invite request after either process restarts.
fn assert_same_request_id(provider: &EncryptedMlsProvider, scenario: &OfflineInvitationScenario) {
    let resumed = prepare_group_invitation(provider, 501, 2).expect("resume invitation request");
    assert_eq!(resumed.request_id, scenario.request_id);
    assert!(!resumed.completed);
}

/// create_replacement_invitation pins the fresh KeyPackage and records its Welcome for delivery.
fn create_replacement_invitation(
    inviter: &EncryptedMlsProvider,
    invitee: &EncryptedMlsProvider,
    alice: &AgentIdentity,
    bob: &AgentIdentity,
    scenario: &OfflineInvitationScenario,
) -> Vec<u8> {
    let package = create_key_package(invitee, bob).expect("create replacement package");
    pin_verified_identities(inviter, invitee, alice, &package);
    let request_id = &scenario.request_id;
    create_group_invitation_once(inviter, alice, 501, 2, request_id, Some("Bob"), &package)
        .expect("complete invitation using replacement package");
    invitation_welcome(inviter)
}

/// pin_verified_identities pins the exact replacement package and the inviter before group setup.
fn pin_verified_identities(
    inviter: &EncryptedMlsProvider,
    invitee: &EncryptedMlsProvider,
    alice: &AgentIdentity,
    bob_package: &[u8],
) {
    pin_invitee_identity(inviter, bob_package);
    pin_inviter_identity(inviter, invitee, alice);
}

/// pin_invitee_identity checks the fresh signed KeyPackage against Bob's expected name.
fn pin_invitee_identity(inviter: &EncryptedMlsProvider, package: &[u8]) {
    let fingerprint = peer_fingerprint(inviter, "Bob", package).expect("verify Bob identity");
    pin_peer_identity(inviter, 2, "Bob", &fingerprint).expect("pin verified Bob identity");
}

/// pin_inviter_identity gives the returning invitee the verified signer needed to accept Welcome.
fn pin_inviter_identity(
    inviter: &EncryptedMlsProvider,
    invitee: &EncryptedMlsProvider,
    alice: &AgentIdentity,
) {
    let package = create_key_package(inviter, alice).expect("create Alice verification package");
    let fingerprint = peer_fingerprint(invitee, "Alice", &package).expect("verify Alice identity");
    pin_peer_identity(invitee, 1, "Alice", &fingerprint).expect("pin verified Alice identity");
}

/// invitation_welcome extracts the exact opaque Welcome persisted in the lifecycle outbox.
fn invitation_welcome(provider: &EncryptedMlsProvider) -> Vec<u8> {
    let entry = provider
        .pending_lifecycle_outbox()
        .expect("read invitation outbox")
        .into_iter()
        .find(|entry| entry.kind == "welcome")
        .expect("find Welcome outbox entry");
    hex::decode(entry.payload_hex).expect("decode Welcome envelope")
}

/// join_recovered_invitee applies the Welcome through the one-time local receipt operation.
fn join_recovered_invitee(invitee: &EncryptedMlsProvider, welcome: &[u8]) {
    join_group_from_welcome_once(invitee, 901, 501, "claude:Bob", welcome)
        .expect("join resumed invitation");
}

/// assert_recovered_application_message proves both clients share the recovered MLS epoch.
fn assert_recovered_application_message(
    inviter: &EncryptedMlsProvider,
    invitee: &EncryptedMlsProvider,
    alice: &AgentIdentity,
) {
    let ciphertext = encrypt_recovered_message(inviter, alice);
    decrypt_recovered_message(invitee, &ciphertext);
}

/// encrypt_recovered_message writes a test application message with Alice's recovered group state.
fn encrypt_recovered_message(provider: &EncryptedMlsProvider, alice: &AgentIdentity) -> Vec<u8> {
    let mut group = load_conversation_group(provider, 501).expect("load recovered Alice group");
    encrypt_application_message(
        &mut group,
        provider,
        alice.signer(),
        b"offline invite recovered",
    )
    .expect("encrypt recovered-group message")
}

/// decrypt_recovered_message verifies Bob can authenticate and read the recovered application message.
fn decrypt_recovered_message(provider: &EncryptedMlsProvider, ciphertext: &[u8]) {
    let mut group = load_conversation_group(provider, 501).expect("load recovered Bob group");
    let plaintext = decrypt_application_message(&mut group, provider, ciphertext)
        .expect("decrypt recovered-group message");
    assert_eq!(plaintext, b"offline invite recovered");
}
