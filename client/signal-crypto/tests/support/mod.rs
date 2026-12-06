// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Test fixtures for evaluating libsignal's encrypted pairwise session flow.

pub mod pairwise_clients;
pub mod pairwise_messages;

use libsignal_protocol::{
    DeviceId, GenericSignedPreKey, KeyPair, KyberPreKeyId, KyberPreKeyRecord, PreKeyBundle,
    PreKeyId, PreKeyRecord, ProtocolStore, SignedPreKeyId, SignedPreKeyRecord, Timestamp, kem,
};
use rand::{TryRngCore as _, rngs::OsRng};

/// Creates and persists Bob's signed classical and Kyber prekeys for Alice's session setup.
pub async fn issue_prekey_bundle(store: &mut impl ProtocolStore) -> PreKeyBundle {
    let mut random = OsRng.unwrap_err();
    let keys = GeneratedKeys::generate(&mut random);
    let signatures = sign_prekeys(store, &keys, &mut random).await;
    persist_prekeys(store, &keys, &signatures).await;
    create_bundle(store, &keys, &signatures).await
}

/// Holds generated public and private prekey material while the fixture is assembled.
struct GeneratedKeys {
    one_time: KeyPair,
    signed: KeyPair,
    kyber: kem::KeyPair,
}

impl GeneratedKeys {
    /// Generates the classical and post-quantum prekeys required by Signal's prekey handshake.
    fn generate<R: rand::CryptoRng + rand::Rng>(random: &mut R) -> Self {
        Self {
            one_time: KeyPair::generate(random),
            signed: KeyPair::generate(random),
            kyber: kem::KeyPair::generate(kem::KeyType::Kyber1024, random),
        }
    }
}

/// Contains identity signatures over Bob's published prekeys.
struct PrekeySignatures {
    signed: Vec<u8>,
    kyber: Vec<u8>,
}

/// Signs Bob's public prekeys using the identity key trusted by this isolated test fixture.
async fn sign_prekeys<R: rand::CryptoRng + rand::Rng>(
    store: &impl ProtocolStore,
    keys: &GeneratedKeys,
    random: &mut R,
) -> PrekeySignatures {
    let identity = store.get_identity_key_pair().await.expect("identity");
    let signed = identity
        .private_key()
        .calculate_signature(&keys.signed.public_key.serialize(), random)
        .expect("sign signed prekey")
        .to_vec();
    let kyber = identity
        .private_key()
        .calculate_signature(&keys.kyber.public_key.serialize(), random)
        .expect("sign Kyber prekey")
        .to_vec();
    PrekeySignatures { signed, kyber }
}

/// Persists the private keys Bob needs to decrypt Alice's initial message.
async fn persist_prekeys(
    store: &mut impl ProtocolStore,
    keys: &GeneratedKeys,
    signatures: &PrekeySignatures,
) {
    save_classical_prekeys(store, keys, signatures).await;
    save_kyber_prekey(store, keys, signatures).await;
}

/// Saves the one-time and signed classical prekeys consumed by session establishment.
async fn save_classical_prekeys(
    store: &mut impl ProtocolStore,
    keys: &GeneratedKeys,
    signatures: &PrekeySignatures,
) {
    save_one_time_prekey(store, &keys.one_time).await;
    save_signed_classical_prekey(store, &keys.signed, &signatures.signed).await;
}

/// Saves the private one-time key Bob consumes when accepting Alice's initial message.
async fn save_one_time_prekey(store: &mut impl ProtocolStore, key: &KeyPair) {
    store
        .save_pre_key(PreKeyId::from(1), &PreKeyRecord::new(1.into(), key))
        .await
        .expect("save one-time prekey");
}

/// Saves Bob's signed classical prekey together with its identity-key signature.
async fn save_signed_classical_prekey(
    store: &mut impl ProtocolStore,
    key: &KeyPair,
    signature: &[u8],
) {
    let record = SignedPreKeyRecord::new(1.into(), Timestamp::from_epoch_millis(1), key, signature);
    store
        .save_signed_pre_key(SignedPreKeyId::from(1), &record)
        .await
        .expect("save signed prekey");
}

/// Saves the Kyber prekey Bob needs to derive the post-quantum session secret.
async fn save_kyber_prekey(
    store: &mut impl ProtocolStore,
    keys: &GeneratedKeys,
    signatures: &PrekeySignatures,
) {
    store
        .save_kyber_pre_key(
            KyberPreKeyId::from(1),
            &KyberPreKeyRecord::new(
                1.into(),
                Timestamp::from_epoch_millis(1),
                &keys.kyber,
                &signatures.kyber,
            ),
        )
        .await
        .expect("save Kyber prekey");
}

/// Assembles a public bundle without exposing Bob's private keys.
async fn create_bundle(
    store: &impl ProtocolStore,
    keys: &GeneratedKeys,
    signatures: &PrekeySignatures,
) -> PreKeyBundle {
    let identity = store.get_identity_key_pair().await.expect("identity");
    let registration_id = store
        .get_local_registration_id()
        .await
        .expect("registration ID");
    construct_prekey_bundle(registration_id, identity.identity_key(), keys, signatures)
}

/// Constructs the public one-time bundle without exposing Bob's private prekey material.
fn construct_prekey_bundle(
    registration_id: u32,
    identity: &libsignal_protocol::IdentityKey,
    keys: &GeneratedKeys,
    signatures: &PrekeySignatures,
) -> PreKeyBundle {
    PreKeyBundle::new(
        registration_id,
        DeviceId::new(1).expect("valid device ID"),
        Some((1.into(), keys.one_time.public_key)),
        1.into(),
        keys.signed.public_key,
        signatures.signed.clone(),
        1.into(),
        keys.kyber.public_key.clone(),
        signatures.kyber.clone(),
        *identity,
    )
    .expect("create prekey bundle")
}
