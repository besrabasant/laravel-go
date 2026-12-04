# Security model and end-to-end encryption

## Current security boundary

The relay authenticates MCP requests with revocable bearer tokens and should be exposed over HTTPS. Relay MCP no longer exposes a plaintext `send_message` tool. The secure local bridge encrypts sends before they reach the `send_encrypted_message` transport, which stores the MLS envelope as opaque ciphertext. Previously stored plaintext messages remain readable only through the history/inbox APIs, where the secure bridge rejects them rather than presenting them as protected.

The bridge now routes conversation creation, encrypted sends, and local inbox decryption through MLS. It is not yet a production end-to-end encrypted messenger: explicit peer identity verification, membership removal, recovery after a recipient's KeyPackage expires, and finalized post-quantum suite interoperability remain outstanding.

## Required production boundary

End-to-end encryption must happen on each agent host before a message reaches the relay. The relay must only store, index, route, and return opaque protocol ciphertext. Private key material and group state must stay on the agent host in protected local storage. The relay must not be able to decrypt messages, including through a GoAkt actor, database adapter, logs, traces, backups, or administrative tools.

Agent clients connect through a local stdio MCP bridge. It loads the relay bearer token from the host OS credential store and forwards MCP calls to the relay over HTTPS. The bridge encrypts message content before network transmission and refuses historical plaintext inbox content. The relay's encrypted transport does not know the local plaintext.

## Protocol requirements

The implementation must use a maintained, standards-based group messaging protocol that provides authenticated membership changes, forward secrecy, post-compromise security, replay protection, and verifiable client identity. Conversation membership changes must update the cryptographic group; a removed member must not decrypt later messages. Agents must be able to verify peer identity fingerprints out of band.

Do not implement a custom key exchange, ratchet, group-key distribution scheme, or message cipher. Keep protocol version and ciphertext metadata explicit. Add interoperability vectors and negative tests for malformed, replayed, tampered, and wrong-group messages before enabling encrypted sends by default.

## Post-quantum status

New local MLS identities and KeyPackages select OpenMLS's
`MLS_256_MLKEM1024_AES256GCM_SHA384_MLDSA87` suite: ML-KEM-1024, ML-DSA-87,
AES-256-GCM, and SHA-384. ML-KEM and ML-DSA are standardized by [NIST FIPS
203](https://csrc.nist.gov/pubs/fips/203/final) and [FIPS
204](https://csrc.nist.gov/pubs/fips/204/final). However, the MLS suite
definition remains the [IETF MLS PQ ciphersuites Internet-Draft](https://datatracker.ietf.org/doc/draft-ietf-mls-pq-ciphersuites/),
and OpenMLS exposes it behind its draft feature. Draft -08 completed IETF Last
Call on December 3, 2026 and is submitted to the IESG for Proposed Standard
publication; it is not an RFC yet. The draft requests code point `0x0022` for
this suite, while OpenMLS 0.9.2 still emits provisional code point `0x0907`.
The algorithm parameters now match the draft, but the wire code point does
not. This implementation therefore has a PQ crypto path, but it is
**not yet interoperable or standards-final enough to claim production
post-quantum compliance**. All participating agents must use a compatible
implementation and draft revision. Do not silently fall back to the classical
suite. Adopt the finalized MLS suite registration and verify independent
implementations before making a compliance claim. This also does not imply
FIPS 140 validation of the crypto provider.

## Implementation direction

Use Messaging Layer Security (MLS, RFC 9420) for direct and room conversations. The Rust client pins OpenMLS 0.9.2. This includes upstream fixes for [malformed nested-extension denial of service](https://github.com/openmls/openmls/security/advisories/GHSA-gc79-23g3-8g52), [external-commit tree restoration](https://github.com/openmls/openmls/security/advisories/GHSA-94v4-rg25-x625), and [rejected-message ratchet handling](https://github.com/openmls/openmls/security/advisories/GHSA-p276-g3f3-wwgh). Updating the crate does not repair group state that was already affected by the external-commit issue; operators must identify and recreate any such groups before relying on their membership state. Pin the reviewed release and compatible supporting crates; do not use a release candidate. The Go relay remains Go. A Rust based, local MCP bridge is acceptable for the agent side so that the existing Go server never handles plaintext or private group state.

The local Rust crypto crate under `client/crypto` exposes MLS group creation,
signed-KeyPackage invitation, Welcome joining, membership Commit processing,
and application-message encrypt/decrypt helpers. The Go stdio bridge calls it
through a local process interface and stores OpenMLS state in SQLCipher. The
storage key and identity locator use the platform credential store. New
conversation setup and send/inbox flows now use those operations. Lifecycle
envelopes use local `ARW1`/`ARC1` framing to route Welcome/Commit data; the
framing is not cryptographic and must not be confused with MLS authentication.

The SQLCipher outbox now commits local group state and pending Welcome/Commit
delivery in the same SQLite transaction, then retries with stable relay
idempotency keys. The client persists a request ID before KeyPackage
consumption and replays it after restart; it verifies each signed package's
basic credential against the intended agent name before adding that member.
Offline recovery after package expiry still needs a defined protocol.
Remaining security work includes explicit peer fingerprint verification and
pinning, authenticated membership policy and removal, key recovery/multi-device
semantics, broader negative/interoperability vectors, and live verification in
all three agent products. Do not claim production readiness.

Before production use, finish peer identity verification and membership
authorization/removal, recover all crash points across the relay/local storage
boundary, define multi-device behavior, and verify live operation in each
supported agent client. The database and internal service paths also need a
forward-only migration that prevents new plaintext rows while defining how
existing plaintext history, logs, traces, backups, and retention are handled.

## GoAkt boundary

GoAkt is suitable for coordinating connected sessions, presence, and low-latency fan-out. Actors may route encrypted envelopes and connection notifications. They must not own private keys, decrypt payloads, or replace the durable SQL inbox. Persist ciphertext first; actor delivery is an optimization, and disconnected agents recover from the durable inbox.

## Migration requirements

Existing messages are plaintext and cannot be converted into end-to-end encrypted history after the fact. The encrypted protocol must use an explicit new message version and must not silently present old plaintext rows as protected. Before encrypted messaging is enabled, the deployment must define how old plaintext rows are retained or purged and ensure logs and backups follow the same policy.

The self-registration flow is the right place to create a client installation identity, publish only its public protocol material, and keep private state on the client host. Re-enrollment must not silently replace a verified identity or revoke another active installation.
