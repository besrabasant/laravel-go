# Local cryptography client

`client/crypto` is an early Rust crate for MLS-backed agent messaging. It pins
OpenMLS and its SQLite storage provider and uses SQLCipher to protect persisted
MLS state at rest. New identities and signed KeyPackages select the pure-PQ
ML-KEM-1024 + ML-DSA-87 suite, with AES-256-GCM and SHA-512. OpenMLS gates this
suite behind the IETF draft feature; see the [post-quantum status](security.md#post-quantum-status)
before treating it as production compliant. It can create an MLS group, add a
member from a signed KeyPackage, produce a Welcome, join from that Welcome,
and encrypt or decrypt application messages. The Welcome join path checks the
relay conversation's expected MLS group ID before persisting the joined group.
The installed Go
stdio MCP bridge currently handles local credential storage and forwards relay
tool calls; it does not call this crate or encrypt message content. Supported
agent flows therefore remain plaintext despite the relay's separate
opaque-envelope transport. See the [security model](security.md) for the full
boundary and outstanding production requirements.

## Build and verify

Install Rust 1.91 or later, then run:

```sh
cargo test --manifest-path client/crypto/Cargo.toml
```

The tests verify that an MLS group member can decrypt an application message,
an unrelated member cannot, the wire payload does not contain the plaintext,
the Welcome is bound to the expected conversation group ID, MLS group state and
device identity survive encrypted SQLite storage reopen, missing identity
state fails closed, and a wrong database key cannot read that state.

## Storage key contract

The one-time enrollment path must call
`provision_storage_key(&SystemSecretStore, installation_id)` to create a 32-byte
key in the platform credential store. Each bridge process then calls
`load_storage_key` with the same installation ID; bridge startup never creates
a missing key. The implementation uses macOS Keychain, Windows Credential
Manager, or Linux Secret Service via the `keyring` crate. Pass the returned key
to `EncryptedMlsProvider::open(path, &key)`. It is held in a zeroizing wrapper
and is never written beside the database.

The first run must have an unlocked OS credential store. Headless Linux hosts
without Secret Service fail closed; an embedding host can implement
`SecretStore` for a reviewed KMS or secret manager. There is no plaintext file
or environment-variable fallback. Losing or deleting the key makes local MLS
state unreadable; rotation and recovery workflows are not implemented yet.

The enrollment command invokes this crate to create an identity and publish its
first KeyPackage through MCP. The Go agent message bridge does not yet call the
group or message APIs. It still forwards plaintext messages and doesn't
process Welcomes or MLS commits automatically. Peer verification, durable
Welcome delivery/retry, conversation membership workflows, identity recovery,
and multi-device behavior are unimplemented. Do not use this as production
messaging yet.
