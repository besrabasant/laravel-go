use agent_relay_crypto::{
    EncryptedMlsProvider, decrypt_application_message, encrypt_application_message,
};
use openmls::prelude::*;
use openmls_basic_credential::SignatureKeyPair;

fn credential(
    identity: &[u8],
    provider: &impl OpenMlsProvider,
) -> (CredentialWithKey, SignatureKeyPair) {
    let credential = BasicCredential::new(identity.to_vec());
    let signer =
        SignatureKeyPair::new(Ciphersuite::MLS_128_DHKEMX25519_AES128GCM_SHA256_Ed25519.into())
            .expect("create signing key");
    signer.store(provider.storage()).expect("store signing key");
    (
        CredentialWithKey {
            credential: credential.into(),
            signature_key: signer.to_public_vec().into(),
        },
        signer,
    )
}

#[test]
fn relay_payload_is_opaque_and_only_group_members_decrypt_it() {
    let suite = Ciphersuite::MLS_128_DHKEMX25519_AES128GCM_SHA256_Ed25519;
    let alice_directory = tempfile::tempdir().expect("create Alice storage directory");
    let bob_directory = tempfile::tempdir().expect("create Bob storage directory");
    let mallory_directory = tempfile::tempdir().expect("create outsider storage directory");
    let alice_provider =
        EncryptedMlsProvider::open(alice_directory.path().join("mls.sqlite3"), &[0x11; 32])
            .expect("open Alice encrypted state");
    let bob_provider =
        EncryptedMlsProvider::open(bob_directory.path().join("mls.sqlite3"), &[0x22; 32])
            .expect("open Bob encrypted state");
    let mallory_provider =
        EncryptedMlsProvider::open(mallory_directory.path().join("mls.sqlite3"), &[0x33; 32])
            .expect("open outsider encrypted state");
    let (alice_credential, alice_signer) = credential(b"agent-codex", &alice_provider);
    let (bob_credential, bob_signer) = credential(b"agent-claude", &bob_provider);
    let (mallory_credential, mallory_signer) = credential(b"outsider", &mallory_provider);

    let key_package = KeyPackage::builder()
        .build(suite, &bob_provider, &bob_signer, bob_credential)
        .expect("build Bob key package");
    let group_config = MlsGroupCreateConfig::builder().ciphersuite(suite).build();
    let mut alice_group = MlsGroup::new(
        &alice_provider,
        &alice_signer,
        &group_config,
        alice_credential,
    )
    .expect("create group");

    let (_commit, welcome, _) = alice_group
        .add_members(
            &alice_provider,
            &alice_signer,
            &[key_package.key_package().clone()],
        )
        .expect("add Bob");
    alice_group
        .merge_pending_commit(&alice_provider)
        .expect("merge commit");
    let tree = alice_group.export_ratchet_tree();
    let welcome = match MlsMessageIn::from(welcome).extract() {
        MlsMessageBodyIn::Welcome(welcome) => welcome,
        _ => panic!("expected an MLS welcome message"),
    };
    let mut bob_group = StagedWelcome::new_from_welcome(
        &bob_provider,
        group_config.join_config(),
        welcome.into(),
        Some(tree.into()),
    )
    .expect("stage welcome")
    .into_group(&bob_provider)
    .expect("join group");

    let plaintext = b"Please review the secure enrollment flow.";
    let wire =
        encrypt_application_message(&mut alice_group, &alice_provider, &alice_signer, plaintext)
            .expect("encrypt message");
    assert!(
        !wire
            .windows(plaintext.len())
            .any(|window| window == plaintext)
    );

    let decrypted = decrypt_application_message(&mut bob_group, &bob_provider, &wire)
        .expect("decrypt for group member");
    assert_eq!(decrypted, plaintext);
    assert!(decrypt_application_message(&mut bob_group, &bob_provider, &wire).is_err());

    let mut mallory_group = MlsGroup::new(
        &mallory_provider,
        &mallory_signer,
        &group_config,
        mallory_credential,
    )
    .expect("create outsider group");
    assert!(decrypt_application_message(&mut mallory_group, &mallory_provider, &wire).is_err());
}
