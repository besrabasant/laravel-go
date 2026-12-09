// SPDX-License-Identifier: MIT
// Version: 1.0.0

use std::io::{self, Read};
use std::{env, error::Error, fs, path::Path};

use agent_relay_crypto::{
    ApplicationOutboxEntry, EncryptedMlsProvider, LifecycleOutboxEntry, SystemSecretStore,
    cache_sent_application_message, complete_agent_identity_rotation, complete_application_message,
    complete_peer_inspection, conversation_group_id, create_group_invitation,
    create_group_invitation_once, create_group_member_removal, create_key_package,
    decrypt_application_message, decrypt_authenticated_message_once, encrypt_application_message,
    encrypt_application_message_once, forget_conversation, forget_peer_pin,
    group_member_identities, identity_fingerprint, join_group_from_welcome,
    join_group_from_welcome_once, load_conversation_group, load_identity, load_or_create_identity,
    load_storage_key, local_state, peer_fingerprint, pending_application_outbox,
    pending_group_invitations, pin_peer_identity, pinned_peer_identity, prepare_group_invitation,
    prepare_peer_inspection, process_commit_message_once, provision_storage_key,
    reject_application_message, rotate_agent_identity, rotate_peer_identity_pin,
};
use serde::Serialize;
use sha2::{Digest, Sha256};

#[derive(Serialize)]
struct KeyPackageOutput {
    fingerprint: String,
    key_package_hex: String,
}

#[derive(Serialize)]
struct HexOutput {
    value_hex: String,
}

/// Output of `decrypt-message-stdin`: the plaintext and, when proven, the
/// MLS-authenticated sender. The sender fields are omitted when unknown, so
/// readers of the older `value_hex`-only output keep working and readers that
/// need the sender fail closed.
#[derive(Serialize)]
struct DecryptedMessageOutput {
    value_hex: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    sender_identity: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    sender_fingerprint: Option<String>,
}

#[derive(Serialize)]
struct EncryptedApplicationMessageOutput {
    ciphertext_hex: String,
    existing_message_id: Option<i64>,
}

#[derive(serde::Deserialize)]
struct SentMessageCacheInput {
    ciphertext_hex: String,
    plaintext_hex: String,
}

#[derive(Serialize)]
struct InviteOutput {
    queued: bool,
    completed: bool,
}

fn main() {
    if let Err(error) = run() {
        eprintln!("{error}");
        std::process::exit(1);
    }
}

fn run() -> Result<(), Box<dyn Error>> {
    let arguments: Vec<String> = env::args().collect();
    match arguments.get(1).map(String::as_str) {
        Some("key-package") if arguments.len() == 5 => create_key_package_command(&arguments),
        Some("key-package-existing") if arguments.len() == 5 => create_key_package_existing_command(&arguments),
        Some("invite") if arguments.len() == 8 => invite_command(&arguments),
        Some("join-welcome") if arguments.len() == 6 => join_welcome_command(&arguments),
        Some("invite-prepare") if arguments.len() == 6 => invite_prepare_command(&arguments),
        Some("invite-list") if arguments.len() == 4 => invite_list_command(&arguments),
        Some("invite-stdin") if arguments.len() == 9 => invite_stdin_command(&arguments),
        Some("remove-member-prepare") if arguments.len() == 8 => remove_member_prepare_command(&arguments),
        Some("peer-fingerprint") if arguments.len() == 5 => peer_fingerprint_command(&arguments),
        Some("peer-pin") if arguments.len() == 7 => peer_pin_command(&arguments),
        Some("peer-pin-get") if arguments.len() == 5 => peer_pin_get_command(&arguments),
        Some("group-members") if arguments.len() == 5 => group_members_command(&arguments),
        Some("peer-pin-rotate") if arguments.len() == 8 => peer_pin_rotate_command(&arguments),
        Some("self-fingerprint") if arguments.len() == 5 => self_fingerprint_command(&arguments),
        Some("identity-rotate") if arguments.len() == 5 => identity_rotate_command(&arguments),
        Some("identity-rotation-complete") if arguments.len() == 5 => identity_rotation_complete_command(&arguments),
        Some("peer-inspect-prepare") if arguments.len() == 6 => peer_inspect_prepare_command(&arguments),
        Some("peer-inspect-complete") if arguments.len() == 6 => peer_inspect_complete_command(&arguments),
        Some("join-welcome-stdin") if arguments.len() == 7 => join_welcome_stdin_command(&arguments),
        Some("process-commit-stdin") if arguments.len() == 7 => process_commit_stdin_command(&arguments),
        Some("decrypt-message-stdin") if arguments.len() == 6 => decrypt_message_stdin_command(&arguments),
        Some("encrypt-application-message-stdin") if arguments.len() == 7 => encrypt_application_message_once_command(&arguments),
        Some("application-outbox-list") if arguments.len() == 4 => application_outbox_list_command(&arguments),
        Some("application-outbox-complete") if arguments.len() == 6 => application_outbox_complete_command(&arguments),
        Some("application-outbox-reject") if arguments.len() == 6 => application_outbox_reject_command(&arguments),
        Some("local-state") if arguments.len() == 4 => local_state_command(&arguments),
        Some("forget-conversation") if arguments.len() == 5 => forget_conversation_command(&arguments),
        Some("forget-peer-pin") if arguments.len() == 5 => forget_peer_pin_command(&arguments),
        Some("message-sent-cache") if arguments.len() == 6 => sent_message_cache_command(&arguments),
        Some("message-ack") if arguments.len() == 5 => acknowledge_message_command(&arguments),
        Some("outbox-list") if arguments.len() == 4 => outbox_list_command(&arguments),
        Some("outbox-ack") if arguments.len() == 5 => outbox_ack_command(&arguments),
        Some("encrypt") if arguments.len() == 7 => encrypt_command(&arguments),
        Some("decrypt") if arguments.len() == 6 => decrypt_command(&arguments),
        Some("encrypt-stdin") if arguments.len() == 6 => encrypt_stdin_command(&arguments),
        Some("decrypt-stdin") if arguments.len() == 5 => decrypt_stdin_command(&arguments),
        _ => Err(
            "invalid command arguments; use key-package, key-package-existing, peer-pin-get, identity-rotate, identity-rotation-complete, invite-stdin, join-welcome-stdin, process-commit-stdin, decrypt-message-stdin, encrypt-application-message-stdin, application-outbox-list, application-outbox-complete, application-outbox-reject, local-state, forget-conversation, forget-peer-pin, message-sent-cache, message-ack, encrypt-stdin, outbox-list, or outbox-ack"
                .into(),
        ),
    }
}

fn identity_rotate_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let rotation = rotate_agent_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    println!("{}", serde_json::to_string(&rotation)?);
    Ok(())
}

fn identity_rotation_complete_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let rotation_id = &arguments[4];
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    complete_agent_identity_rotation(&provider, rotation_id)?;
    println!("{{\"completed\":true}}");
    Ok(())
}

fn peer_fingerprint_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let expected_name = &arguments[4];
    let mut key_package = Vec::new();
    io::stdin().read_to_end(&mut key_package)?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let fingerprint = peer_fingerprint(&provider, expected_name, &key_package)?;
    println!("{}", serde_json::json!({"fingerprint": fingerprint}));
    Ok(())
}

fn peer_pin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let agent_id = parse_agent_id(&arguments[4])?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    pin_peer_identity(&provider, agent_id, &arguments[5], &arguments[6])?;
    println!("{{\"pinned\":true}}");
    Ok(())
}

fn peer_pin_get_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let agent_id = parse_agent_id(&arguments[4])?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let pin = pinned_peer_identity(&provider, agent_id)?;
    println!("{}", serde_json::to_string(&pin)?);
    Ok(())
}

/// Prints `{"members":[...]}`, the credential identities of the local MLS
/// group for one conversation, for the bridge's direct-conversation check.
fn group_members_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let (provider, _) = open_existing_provider(&arguments[2], Path::new(&arguments[3]))?;
    let members = group_member_identities(&provider, conversation_id)?;
    println!("{}", serde_json::json!({ "members": members }));
    Ok(())
}

fn peer_pin_rotate_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let agent_id = parse_agent_id(&arguments[4])?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    rotate_peer_identity_pin(
        &provider,
        agent_id,
        &arguments[5],
        &arguments[6],
        &arguments[7],
    )?;
    println!("{{\"rotated\":true}}");
    Ok(())
}

fn self_fingerprint_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let identity = load_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    println!(
        "{}",
        serde_json::json!({"fingerprint": identity_fingerprint(&identity)})
    );
    Ok(())
}

fn peer_inspect_prepare_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let target_agent_id = parse_agent_id(&arguments[5])?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    println!(
        "{}",
        serde_json::to_string(&prepare_peer_inspection(
            &provider,
            conversation_id,
            target_agent_id
        )?)?
    );
    Ok(())
}

fn peer_inspect_complete_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let target_agent_id = parse_agent_id(&arguments[5])?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    complete_peer_inspection(&provider, conversation_id, target_agent_id)?;
    println!("{{\"completed\":true}}");
    Ok(())
}

fn remove_member_prepare_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let conversation_id = parse_conversation_id(&arguments[5])?;
    let target_agent_id = parse_agent_id(&arguments[6])?;
    let expected_agent_name = &arguments[7];
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let identity = load_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    create_group_member_removal(
        &provider,
        &identity,
        conversation_id,
        target_agent_id,
        expected_agent_name,
    )?;
    println!("{{\"queued\":true}}");
    Ok(())
}

fn encrypt_stdin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let conversation_id = parse_conversation_id(&arguments[5])?;
    let mut plaintext = Vec::new();
    io::stdin().read_to_end(&mut plaintext)?;
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let identity = load_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    let mut group = load_conversation_group(&provider, conversation_id)?;
    let ciphertext =
        encrypt_application_message(&mut group, &provider, identity.signer(), &plaintext)?;
    println!(
        "{}",
        serde_json::to_string(&HexOutput {
            value_hex: hex::encode(ciphertext)
        })?
    );
    Ok(())
}

fn decrypt_stdin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let mut ciphertext = Vec::new();
    io::stdin().read_to_end(&mut ciphertext)?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let mut group = load_conversation_group(&provider, conversation_id)?;
    let plaintext = decrypt_application_message(&mut group, &provider, &ciphertext)?;
    println!(
        "{}",
        serde_json::to_string(&HexOutput {
            value_hex: hex::encode(plaintext)
        })?
    );
    Ok(())
}

fn decrypt_message_stdin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let message_id = parse_message_id(&arguments[5])?;
    let mut ciphertext = Vec::new();
    io::stdin().read_to_end(&mut ciphertext)?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let message =
        decrypt_authenticated_message_once(&provider, message_id, conversation_id, &ciphertext)?;
    let (sender_identity, sender_fingerprint) = match message.sender {
        Some(sender) => (Some(sender.identity), Some(sender.fingerprint)),
        None => (None, None),
    };
    println!(
        "{}",
        serde_json::to_string(&DecryptedMessageOutput {
            value_hex: hex::encode(message.plaintext),
            sender_identity,
            sender_fingerprint,
        })?
    );
    Ok(())
}

fn encrypt_application_message_once_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let conversation_id = parse_conversation_id(&arguments[5])?;
    let idempotency_key = &arguments[6];
    let mut plaintext = Vec::new();
    io::stdin().read_to_end(&mut plaintext)?;
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let identity = load_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    let message = encrypt_application_message_once(
        &provider,
        &identity,
        idempotency_key,
        conversation_id,
        &plaintext,
    )?;
    println!(
        "{}",
        serde_json::to_string(&EncryptedApplicationMessageOutput {
            ciphertext_hex: hex::encode(message.ciphertext),
            existing_message_id: message.existing_message_id,
        })?
    );
    Ok(())
}

fn application_outbox_list_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let pending: Vec<ApplicationOutboxEntry> = pending_application_outbox(&provider)?;
    println!("{}", serde_json::to_string(&pending)?);
    Ok(())
}

fn application_outbox_complete_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let idempotency_key = &arguments[4];
    let message_id = parse_message_id(&arguments[5])?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    complete_application_message(&provider, idempotency_key, message_id)?;
    println!("{{\"completed\":true}}");
    Ok(())
}

fn application_outbox_reject_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    reject_application_message(&provider, &arguments[4], &arguments[5])?;
    println!("{{\"rejected\":true}}");
    Ok(())
}

fn local_state_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let (provider, _) = open_existing_provider(&arguments[2], Path::new(&arguments[3]))?;
    println!("{}", serde_json::to_string(&local_state(&provider)?)?);
    Ok(())
}

fn forget_conversation_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let conversation_id = parse_conversation_id(&arguments[4])? as i64;
    let (provider, _) = open_existing_provider(&arguments[2], Path::new(&arguments[3]))?;
    forget_conversation(&provider, conversation_id)?;
    println!("{{\"forgotten\":true}}");
    Ok(())
}

fn forget_peer_pin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let agent_id = parse_agent_id(&arguments[4])? as i64;
    let (provider, _) = open_existing_provider(&arguments[2], Path::new(&arguments[3]))?;
    forget_peer_pin(&provider, agent_id)?;
    println!("{{\"forgotten\":true}}");
    Ok(())
}

fn sent_message_cache_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let message_id = parse_message_id(&arguments[5])?;
    let mut encoded = Vec::new();
    io::stdin().read_to_end(&mut encoded)?;
    let input: SentMessageCacheInput = serde_json::from_slice(&encoded)?;
    let ciphertext = hex::decode(input.ciphertext_hex)?;
    let plaintext = hex::decode(input.plaintext_hex)?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    cache_sent_application_message(
        &provider,
        message_id,
        conversation_id,
        &ciphertext,
        &plaintext,
    )?;
    println!("{{\"cached\":true}}");
    Ok(())
}

fn create_key_package_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    prepare_private_database_path(database_path)?;

    let secret_store = SystemSecretStore;
    let storage_key = provision_storage_key(&secret_store, installation_id)?;
    let provider = EncryptedMlsProvider::open(database_path, &storage_key)?;
    set_private_file_permissions(database_path)?;
    let identity = load_or_create_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    let key_package = create_key_package(&provider, &identity)?;
    let fingerprint = Sha256::digest(identity.signer().to_public_vec());

    println!(
        "{}",
        serde_json::to_string(&KeyPackageOutput {
            fingerprint: hex::encode(fingerprint),
            key_package_hex: hex::encode(key_package),
        })?
    );
    Ok(())
}

fn create_key_package_existing_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let identity = load_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    let key_package = create_key_package(&provider, &identity)?;
    let fingerprint = Sha256::digest(identity.signer().to_public_vec());

    println!(
        "{}",
        serde_json::to_string(&KeyPackageOutput {
            fingerprint: hex::encode(fingerprint),
            key_package_hex: hex::encode(key_package),
        })?
    );
    Ok(())
}

fn invite_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let conversation_id = parse_conversation_id(&arguments[5])?;
    let target_agent_id = parse_agent_id(&arguments[6])?;
    invite(
        installation_id,
        agent_identity,
        database_path,
        conversation_id,
        target_agent_id,
        hex::decode(&arguments[7])?,
    )
}

fn invite_stdin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let conversation_id = parse_conversation_id(&arguments[5])?;
    let target_agent_id = parse_agent_id(&arguments[6])?;
    let request_id = &arguments[7];
    let expected_agent_name = &arguments[8];
    let mut key_package = Vec::new();
    io::stdin().read_to_end(&mut key_package)?;
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let identity = load_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    let queued = create_group_invitation_once(
        &provider,
        &identity,
        conversation_id,
        target_agent_id,
        request_id,
        Some(expected_agent_name),
        &key_package,
    )?;
    println!(
        "{}",
        serde_json::to_string(&InviteOutput {
            queued,
            completed: true
        })?
    );
    Ok(())
}

fn invite_prepare_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let target_agent_id = parse_agent_id(&arguments[5])?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let operation = prepare_group_invitation(&provider, conversation_id, target_agent_id)?;
    println!("{}", serde_json::to_string(&operation)?);
    Ok(())
}

fn invite_list_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    println!(
        "{}",
        serde_json::to_string(&pending_group_invitations(&provider)?)?
    );
    Ok(())
}

fn invite(
    installation_id: &str,
    agent_identity: &str,
    database_path: &Path,
    conversation_id: u64,
    target_agent_id: u64,
    key_package: Vec<u8>,
) -> Result<(), Box<dyn Error>> {
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let identity = load_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    create_group_invitation(
        &provider,
        &identity,
        conversation_id,
        target_agent_id,
        &key_package,
    )?;
    println!(
        "{}",
        serde_json::to_string(&InviteOutput {
            queued: true,
            completed: true
        })?
    );
    Ok(())
}

fn outbox_list_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let pending: Vec<LifecycleOutboxEntry> = provider.pending_lifecycle_outbox()?;
    println!("{}", serde_json::to_string(&pending)?);
    Ok(())
}

fn outbox_ack_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let id = arguments[4].parse::<i64>()?;
    if id <= 0 {
        return Err("outbox ID must be positive".into());
    }
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    provider.acknowledge_lifecycle_outbox(id)?;
    println!("{{\"acknowledged\":true}}");
    Ok(())
}

fn parse_agent_id(value: &str) -> Result<u64, Box<dyn Error>> {
    let id = value.parse::<u64>()?;
    if id == 0 {
        return Err("agent ID must be positive".into());
    }
    Ok(id)
}

fn process_commit_stdin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let conversation_id = parse_conversation_id(&arguments[5])?;
    let message_id = parse_message_id(&arguments[6])?;
    let mut commit = Vec::new();
    io::stdin().read_to_end(&mut commit)?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    process_commit_message_once(
        &provider,
        message_id,
        conversation_id,
        agent_identity,
        &commit,
    )?;
    println!(
        "{}",
        serde_json::to_string(&HexOutput {
            value_hex: hex::encode(conversation_group_id(conversation_id).as_slice())
        })?
    );
    Ok(())
}

fn join_welcome_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    join_welcome(
        installation_id,
        database_path,
        conversation_id,
        hex::decode(&arguments[5])?,
    )
}

fn join_welcome_stdin_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let conversation_id = parse_conversation_id(&arguments[5])?;
    let message_id = parse_message_id(&arguments[6])?;
    let mut welcome = Vec::new();
    io::stdin().read_to_end(&mut welcome)?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    join_group_from_welcome_once(
        &provider,
        message_id,
        conversation_id,
        agent_identity,
        &welcome,
    )?;
    println!("{{\"joined\":true}}");
    Ok(())
}

fn acknowledge_message_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let message_id = parse_message_id(&arguments[4])?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    provider.acknowledge_message(message_id)?;
    println!("{{\"acknowledged\":true}}");
    Ok(())
}

fn parse_message_id(value: &str) -> Result<i64, Box<dyn Error>> {
    let id = value.parse::<i64>()?;
    if id <= 0 {
        return Err("message ID must be positive".into());
    }
    Ok(id)
}

fn join_welcome(
    installation_id: &str,
    database_path: &Path,
    conversation_id: u64,
    welcome: Vec<u8>,
) -> Result<(), Box<dyn Error>> {
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let group =
        join_group_from_welcome(&provider, &conversation_group_id(conversation_id), &welcome)?;
    println!(
        "{}",
        serde_json::to_string(&HexOutput {
            value_hex: hex::encode(group.group_id().as_slice()),
        })?
    );
    Ok(())
}

fn encrypt_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let agent_identity = &arguments[3];
    let database_path = Path::new(&arguments[4]);
    let conversation_id = parse_conversation_id(&arguments[5])?;
    let plaintext = hex::decode(&arguments[6])?;
    let (provider, secret_store) = open_existing_provider(installation_id, database_path)?;
    let identity = load_identity(
        &provider,
        &secret_store,
        installation_id,
        agent_identity.as_bytes(),
    )?;
    let mut group = load_conversation_group(&provider, conversation_id)?;
    let ciphertext =
        encrypt_application_message(&mut group, &provider, identity.signer(), &plaintext)?;
    println!(
        "{}",
        serde_json::to_string(&HexOutput {
            value_hex: hex::encode(ciphertext),
        })?
    );
    Ok(())
}

fn decrypt_command(arguments: &[String]) -> Result<(), Box<dyn Error>> {
    let installation_id = &arguments[2];
    let database_path = Path::new(&arguments[3]);
    let conversation_id = parse_conversation_id(&arguments[4])?;
    let ciphertext = hex::decode(&arguments[5])?;
    let (provider, _) = open_existing_provider(installation_id, database_path)?;
    let mut group = load_conversation_group(&provider, conversation_id)?;
    let plaintext = decrypt_application_message(&mut group, &provider, &ciphertext)?;
    println!(
        "{}",
        serde_json::to_string(&HexOutput {
            value_hex: hex::encode(plaintext),
        })?
    );
    Ok(())
}

fn open_existing_provider(
    installation_id: &str,
    database_path: &Path,
) -> Result<(EncryptedMlsProvider, SystemSecretStore), Box<dyn Error>> {
    prepare_private_database_path(database_path)?;
    let secret_store = SystemSecretStore;
    let storage_key = load_storage_key(&secret_store, installation_id)?;
    let provider = EncryptedMlsProvider::open(database_path, &storage_key)?;
    set_private_file_permissions(database_path)?;
    Ok((provider, secret_store))
}

fn parse_conversation_id(value: &str) -> Result<u64, Box<dyn Error>> {
    let conversation_id = value.parse::<u64>()?;
    if conversation_id == 0 {
        return Err("conversation ID must be positive".into());
    }
    Ok(conversation_id)
}

fn prepare_private_database_path(path: &Path) -> Result<(), Box<dyn Error>> {
    let parent = path
        .parent()
        .ok_or("database path must have a parent directory")?;
    fs::create_dir_all(parent)?;
    set_private_directory_permissions(parent)?;
    if path.exists() {
        set_private_file_permissions(path)?;
    }
    Ok(())
}

#[cfg(unix)]
fn set_private_directory_permissions(path: &Path) -> Result<(), Box<dyn Error>> {
    use std::os::unix::fs::PermissionsExt;
    fs::set_permissions(path, fs::Permissions::from_mode(0o700))?;
    Ok(())
}

#[cfg(not(unix))]
fn set_private_directory_permissions(_path: &Path) -> Result<(), Box<dyn Error>> {
    Ok(())
}

#[cfg(unix)]
fn set_private_file_permissions(path: &Path) -> Result<(), Box<dyn Error>> {
    use std::os::unix::fs::PermissionsExt;
    fs::set_permissions(path, fs::Permissions::from_mode(0o600))?;
    Ok(())
}

#[cfg(not(unix))]
fn set_private_file_permissions(_path: &Path) -> Result<(), Box<dyn Error>> {
    Ok(())
}
