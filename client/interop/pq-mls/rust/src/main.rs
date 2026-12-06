// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! Exchanges one PQ MLS message and reply with an independent Go implementation.

use std::error::Error;
use std::io::{self, BufRead, Write};

use openmls::prelude::*;
use openmls_basic_credential::SignatureKeyPair;
use openmls_rust_crypto::OpenMlsRustCrypto;
use serde::{Deserialize, Serialize};
use tls_codec::{Deserialize as TlsDeserialize, Serialize as TlsSerialize};

/// Selects the candidate PQ suite under test, not a production protocol profile.
const PROBE_CIPHERSUITE: Ciphersuite = Ciphersuite::MLS_256_MLKEM1024_AES256GCM_SHA384_MLDSA87;
/// Keeps the local probe group identifier identical to the Go driver's group.
const PROBE_GROUP_ID: u64 = 4242;

#[derive(Deserialize)]
/// Carries the serialized Go KeyPackage or encrypted application reply.
struct ProbeRequest {
    /// Hex-encoded Go KeyPackage or Go reply ciphertext.
    key_package_hex: String,
    /// Hex-encoded application ciphertext sent by the Go member.
    reply_hex: Option<String>,
}

#[derive(Serialize)]
/// Carries OpenMLS messages and the final locally decrypted reply.
struct ProbeResponse {
    /// Hex-encoded Welcome created by OpenMLS.
    welcome_hex: String,
    /// Hex-encoded first application message created by OpenMLS.
    message_hex: String,
    /// Plaintext recovered from the reply, present only in the final response.
    reply_plaintext: Option<String>,
}

/// Runs the line-based protocol used by the test-only Go driver.
fn main() {
    if let Err(error) = run() {
        eprintln!("{error}");
        std::process::exit(1);
    }
}

/// Processes a Go KeyPackage, then accepts one encrypted reply line.
fn run() -> Result<(), Box<dyn Error>> {
    let stdin = io::stdin();
    let mut input = stdin.lock();
    let stdout = io::stdout();
    let mut output = stdout.lock();
    exchange(&mut input, &mut output)
}

/// Creates the group and messages, then completes the Go reply exchange.
fn exchange(input: &mut impl BufRead, output: &mut impl Write) -> Result<(), Box<dyn Error>> {
    let request: ProbeRequest = read_json_line(input)?;
    let provider = OpenMlsRustCrypto::default();
    let (mut group, signer, welcome) = create_group(&provider, &request.key_package_hex)?;
    let message = group.create_message(&provider, &signer, b"openmls-to-go")?;
    let message_hex = hex::encode(message.tls_serialize_detached()?);
    write_response(output, &welcome, &message_hex, None)?;
    let reply: ProbeRequest = read_json_line(input)?;
    let reply_hex = reply
        .reply_hex
        .as_deref()
        .ok_or("Go reply is missing ciphertext")?;
    let plaintext = decrypt_reply(&mut group, &provider, reply_hex)?;
    write_response(output, "", "", Some(&plaintext))
}

/// Builds an MLS group and adds the Go member from its signed KeyPackage.
fn create_group(
    provider: &OpenMlsRustCrypto,
    key_package_hex: &str,
) -> Result<(MlsGroup, SignatureKeyPair, String), Box<dyn Error>> {
    let signer = create_signer(provider)?;
    let credential = create_credential(&signer);
    let config = group_config();
    let group_id = GroupId::from_slice(&PROBE_GROUP_ID.to_be_bytes());
    let mut group = MlsGroup::new_with_group_id(provider, &signer, &config, group_id, credential)?;
    let welcome = add_go_member(provider, &signer, &mut group, key_package_hex)?;
    Ok((group, signer, hex::encode(welcome)))
}

/// Creates and persists the local PQ signing key in the memory provider.
fn create_signer(provider: &OpenMlsRustCrypto) -> Result<SignatureKeyPair, Box<dyn Error>> {
    let signer = SignatureKeyPair::new(PROBE_CIPHERSUITE.into())?;
    signer.store(provider.storage())?;
    Ok(signer)
}

/// Binds the probe's stable agent label to its MLS signature key.
fn create_credential(signer: &SignatureKeyPair) -> CredentialWithKey {
    CredentialWithKey {
        credential: BasicCredential::new(b"openmls-peer".to_vec()).into(),
        signature_key: signer.to_public_vec().into(),
    }
}

/// Creates a group that advertises its ratchet tree in the Welcome.
fn group_config() -> MlsGroupCreateConfig {
    MlsGroupCreateConfig::builder()
        .ciphersuite(PROBE_CIPHERSUITE)
        .use_ratchet_tree_extension(true)
        .build()
}

/// Validates the Go KeyPackage, commits its addition, and returns the Welcome.
fn add_go_member(
    provider: &OpenMlsRustCrypto,
    signer: &SignatureKeyPair,
    group: &mut MlsGroup,
    key_package_hex: &str,
) -> Result<Vec<u8>, Box<dyn Error>> {
    let bytes = hex::decode(key_package_hex)?;
    let key_package = KeyPackageIn::tls_deserialize_exact(bytes.as_slice())?
        .validate(provider.crypto(), ProtocolVersion::Mls10)?;
    let (_, welcome, _) = group.add_members(provider, signer, &[key_package])?;
    group.merge_pending_commit(provider)?;
    Ok(welcome.tls_serialize_detached()?)
}

/// Decrypts the Go MLS application message and returns its UTF-8 plaintext.
fn decrypt_reply(
    group: &mut MlsGroup,
    provider: &OpenMlsRustCrypto,
    message_hex: &str,
) -> Result<String, Box<dyn Error>> {
    let bytes = hex::decode(message_hex)?;
    let incoming = MlsMessageIn::tls_deserialize_exact(bytes.as_slice())?;
    let protocol_message = incoming.try_into_protocol_message()?;
    let processed = group.process_message(provider, protocol_message)?;
    let content = match processed.into_content() {
        ProcessedMessageContent::ApplicationMessage(message) => message.into_bytes(),
        _ => return Err("Go reply is not an MLS application message".into()),
    };
    Ok(String::from_utf8(content)?)
}

/// Reads one JSON request terminated by a newline.
fn read_json_line<T: for<'de> Deserialize<'de>>(
    input: &mut impl BufRead,
) -> Result<T, Box<dyn Error>> {
    let mut line = String::new();
    input.read_line(&mut line)?;
    Ok(serde_json::from_str(&line)?)
}

/// Writes one JSON response and flushes it for the waiting Go client.
fn write_response(
    output: &mut impl Write,
    welcome_hex: &str,
    message_hex: &str,
    reply_plaintext: Option<&str>,
) -> Result<(), Box<dyn Error>> {
    let response = ProbeResponse {
        welcome_hex: welcome_hex.into(),
        message_hex: message_hex.into(),
        reply_plaintext: reply_plaintext.map(str::to_owned),
    };
    serde_json::to_writer(&mut *output, &response)?;
    output.write_all(b"\n")?;
    Ok(output.flush()?)
}
