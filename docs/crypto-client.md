<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Local cryptography client

## Active runtime and Signal evaluation

`client/crypto` is still the runtime client used by the Go bridge. The new
`client/signal-crypto` crate is an isolated AGPL-3.0-only integration spike; it
is not yet called by enrollment, the MCP bridge, or the relay. Do not infer
that current conversations use Signal because the spike builds or its tests
pass.

The Signal spike pins `libsignal` revision
`10415b1cce9e96880e6c0161d0380ec133790efc`. It currently provides SQLCipher
storage, explicit peer pins, system credential-store key provisioning, a
transactional ciphertext outbox, and a pairwise request/reply test across
database reopen. `client/storage-key` is a small MIT crate shared by the MLS
and Signal clients for zeroized SQLCipher key provisioning and fail-closed key
loading. Each protocol uses a separate operating-system credential namespace.

Signal's pairwise protocol does not provide MLS group membership. The relay
hub, multi-agent fan-out, authenticated roster changes, member removal,
rotation for all group members, legacy MLS migration, and end-to-end bridge
interoperation remain unimplemented. PQXDH identity authentication remains
classical; peer fingerprints still require out-of-band verification. This
spike does not establish post-quantum authentication or production readiness.

Run its focused checks with:

```sh
cargo test --locked --manifest-path client/storage-key/Cargo.toml
cargo test --locked --manifest-path client/signal-crypto/Cargo.toml
```

The MLS runtime suite remains separately verifiable with the command below.

`client/crypto` is an early Rust crate for MLS-backed agent messaging. It pins
OpenMLS and its SQLite storage provider and uses SQLCipher to protect persisted
MLS state at rest. New identities and signed KeyPackages select the pure-PQ
ML-KEM-1024 + ML-DSA-87 suite, with AES-256-GCM and SHA-384. OpenMLS gates this
suite behind the IETF draft feature; see the [post-quantum status](security.md#post-quantum-status)
before treating it as production compliant. It can create an MLS group, add a
member from a signed KeyPackage, produce a Welcome, join from that Welcome,
and encrypt or decrypt application messages. The Welcome join path checks the
relay conversation's expected MLS group ID before persisting the joined group.
The installed Go stdio MCP bridge invokes this helper locally. `create_conversation`
consumes each selected member's one-time KeyPackage, establishes the local MLS
group, and delivers targeted Welcome and Commit envelopes. `send_message`
encrypts before making a relay request. `read_inbox` applies membership commits,
joins welcomes, and decrypts application messages on the agent host; legacy
plaintext inbox items are rejected without acknowledgement. The relay receives
only opaque MLS payloads through this bridge. See the [security model](security.md)
for remaining limitations; this does not yet satisfy the production-readiness
or post-quantum compliance requirements.

Lifecycle envelopes use local `ARW1`/`ARC1`/`ARI1` framing to route Welcome,
membership Commit, and targeted identity-rotation Commit data. This framing is
not cryptographic and must not be confused with MLS authentication. The bridge
applies a targeted identity Commit on the recipient and provides
`recover_missed_commit` to repair a Commit that an older bridge acknowledged
without applying. Recovery checks the target and applies the MLS Commit locally
before acknowledging it again.

For conversation history, the sender reads its own accepted messages from a
plaintext cache protected by the local SQLCipher database; it does not try to
process its outbound MLS ratchet ciphertext as an inbound message. The bridge
checks the stored ciphertext hash before returning that cached text. Outbound
messages created before this cache existed, and messages whose local cache is
missing or mismatched, are returned with an unavailable-history status and no
plaintext rather than aborting the whole history page. Because the cache is
written after the relay accepts a message, a client crash in that interval can
leave the relay with ciphertext that this installation cannot show as history.
The relay cannot recover that plaintext.

## Build and verify

Install Rust 1.91 or later for the current MLS helper. The Signal spike requires Rust 1.93.1 or later. Then run:

```sh
cargo test --manifest-path client/crypto/Cargo.toml
```

The shared key package is tested separately; it is included in the evaluation
verification commands above.

The tests verify member-only message decryption, opaque wire payloads, Welcome
binding to the relay conversation ID, applying a membership Commit before
decrypting later messages, encrypted SQLite state reopen and closed-database
snapshot restore when the original key is available, fail-closed identity
loading, and rejection of an incorrect database key. Go bridge tests verify
local encryption before relay send, automatic invitation delivery, retrying a
pending invitation after an expired KeyPackage is replaced, local inbox
processing, and refusal of legacy plaintext messages. The expiry retry test
simulates bridge recovery; live recovery after a prolonged agent absence remains
unverified.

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
state unreadable; storage-key backup and restore are not implemented yet.

The enrollment command invokes this crate to create an identity and publish its
first KeyPackage. The Go bridge discovers the authenticated relay agent name at
startup and passes the matching local identity to the helper. Application
plaintext is sent to the helper over stdin, never in process arguments.

The local transport currently uses `ARW1` and `ARC1` framing prefixes around
Welcome and Commit payloads so inbox polling can route those MLS messages to
the right local operation. These prefixes are delivery metadata, not a custom
cryptographic protocol. The client persists a random KeyPackage request ID in
SQLCipher before retrieving the package; interrupted invitations resume during
the next inbox read or conversation creation. The secure bridge replaces the
client's unused KeyPackage at startup and every 24 hours while it stays
connected, and the relay permits a persisted invitation request to resume with
a replacement if its first KeyPackage expires. Peer KeyPackage fingerprint
verification and explicit pinning, plus authenticated membership removal, are
implemented and covered by automated tests. Manual peer pin rollover now
requires the current pin and an out-of-band verified replacement, retains the
old fingerprint for existing groups, and is covered by an MLS migration test.
The `rotate_my_identity` bridge operation now creates a replacement signing
key, updates each locally indexed active group, and writes each Commit to the
encrypted outbox. Its SQLCipher journal recovers a crash between the group
updates and the OS credential-store identity pointer update. The bridge
publishes a replacement KeyPackage, delivers the queued Commits, then retires
the previous signing key. Application messages use a separate SQLCipher outbox:
the MLS ratchet update and exact ciphertext are committed locally before relay
submission, retries send the same ciphertext and idempotency key, and relay
acceptance is recorded with sender history before pending payloads are cleared.
A failed earlier send blocks later sends until it can be resumed, preserving
MLS application-message ordering. A Rust two-agent MLS test covers group update,
outbox persistence, peer pin rollover, and rotation resume; a Go bridge test
covers publication before key retirement. On 2026-12-04, Codex's live rotation
updated three indexed groups and its returned fingerprint matched a subsequent
local fingerprint query; the relay accepted two targeted Commits for
Antigravity. On 2026-12-04, Antigravity's local Codex pin was checked against the
old fingerprint, advanced with the credential-backed helper, and re-read to
confirm the new current fingerprint and preserved old history. Antigravity then
recovered and applied both targeted Commits (relay messages 21 and 22), decrypted
Codex's message 23, and sent encrypted reply 24. Codex decrypted and acknowledged
reply 24. A live three-agent run on
2026-12-04 verified a remaining member applying a removal Commit and decrypting
a later message. Commit, Welcome, and removal records are persisted atomically
with local group changes and retried with stable relay idempotency keys.
Live verification after a client remains offline beyond KeyPackage expiry,
multi-device behavior, and broader
negative/interoperability vectors remain incomplete. The active OpenMLS 0.9.2
client interoperates with the Go `github.com/tmc/mls` package for KeyPackage
validation, but the Go client rejects the 0.9.2 Welcome with `malformed update
path`. A test-only harness verifies a full Welcome plus bidirectional message
exchange with OpenMLS 0.10.0-rc.1 and the pinned Go implementation; run it using
the instructions in [the PQ MLS interop probe](../client/interop/pq-mls/README.md).
The 0.10 candidate is not used by the runtime because it is a release candidate
and its PQ groups, KeyPackages, and stored state are incompatible with 0.9.x.
The IETF PQ MLS suite remains draft-only and its registered code point is not
final. The active runtime is not interoperable across independent MLS
implementations and the application is not post-quantum compliant.
