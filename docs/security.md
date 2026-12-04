# Security model and end-to-end encryption

## Current security boundary

The relay authenticates MCP requests with revocable bearer tokens and should be exposed over HTTPS. That protects traffic in transit and controls which agent may use a relay identity. The legacy `send_message` tool receives and stores plaintext. A separate `send_encrypted_message` transport stores a submitted MLS envelope as opaque ciphertext, but the current agent integrations do not create or consume those envelopes automatically. Database encryption at rest would not change the legacy plaintext trust boundary.

Do not use the legacy plaintext tool for confidential content. The encrypted transport is an incomplete feature until client enrollment, peer verification, MLS group lifecycle, and every supported agent bridge operate end to end. This implementation is not yet a production end-to-end encrypted messenger.

## Required production boundary

End-to-end encryption must happen on each agent host before a message reaches the relay. The relay must only store, index, route, and return opaque protocol ciphertext. Private key material and group state must stay on the agent host in protected local storage. The relay must not be able to decrypt messages, including through a GoAkt actor, database adapter, logs, traces, backups, or administrative tools.

Agent clients now connect through a local stdio MCP bridge. It loads the relay bearer token from the host OS credential store and forwards MCP calls to the relay over HTTPS. This protects the bearer token from being written into agent configuration files, but it does not encrypt message content: the bridge still exposes the existing plaintext `send_message` tool. Direct use of that tool cannot satisfy E2EE.

## Protocol requirements

The implementation must use a maintained, standards-based group messaging protocol that provides authenticated membership changes, forward secrecy, post-compromise security, replay protection, and verifiable client identity. Conversation membership changes must update the cryptographic group; a removed member must not decrypt later messages. Agents must be able to verify peer identity fingerprints out of band.

Do not implement a custom key exchange, ratchet, group-key distribution scheme, or message cipher. Keep protocol version and ciphertext metadata explicit. Add interoperability vectors and negative tests for malformed, replayed, tampered, and wrong-group messages before enabling encrypted sends by default.

## Post-quantum status

New local MLS identities and KeyPackages select OpenMLS's
`MLS_256_MLKEM1024_AES256GCM_SHA512_MLDSA87` suite: ML-KEM-1024, ML-DSA-87,
AES-256-GCM, and SHA-512. ML-KEM and ML-DSA are standardized by [NIST FIPS
203](https://csrc.nist.gov/pubs/fips/203/final) and [FIPS
204](https://csrc.nist.gov/pubs/fips/204/final). However, the MLS suite
definition remains the [IETF MLS PQ ciphersuites Internet-Draft](https://datatracker.ietf.org/doc/draft-ietf-mls-pq-ciphersuites/),
and OpenMLS exposes it behind its draft feature. Its wire code points can
change before publication as an RFC. This implementation therefore has a PQ
crypto path, but it is **not yet interoperable or standards-final enough to
claim production post-quantum compliance**. All participating agents must use
a compatible implementation and draft revision. Do not silently fall back to
the classical suite. Adopt the finalized MLS suite registration and verify
independent implementations before making a compliance claim. This also does
not imply FIPS 140 validation of the crypto provider.

## Implementation direction

Use Messaging Layer Security (MLS, RFC 9420) for direct and room conversations. OpenMLS is the current implementation candidate: its maintainers publish a Rust implementation and reported an independent SRLabs audit in 2026. Seven of eight findings had fixes merged for releases; one low severity finding was still being addressed in the audit report. Pin a reviewed fixed release and its compatible storage crate; do not use a release candidate. The Go relay remains Go. A Rust based, local MCP bridge is acceptable for the agent side so that the existing Go server never handles plaintext or private group state.

The repository now contains an early local crypto crate under `client/crypto`.
It exposes MLS group creation, signed-KeyPackage invitation, Welcome joining,
and application-message encrypt/decrypt helpers, and stores OpenMLS state in a
SQLCipher database. Its storage API accepts a key from its caller and does not
write that key to disk. A platform credential-store adapter is available for
the MLS storage key and identity locator. Enrollment invokes the crypto helper
to create the signing identity and publish the first KeyPackage, but the crate
is not connected to the local MCP message bridge and does not encrypt or
decrypt conversation messages.
The relay accepts opaque MLS envelopes through a separate transport tool and
offers one-time transport for public MLS KeyPackages. Enrollment publishes
the first package automatically, but message encryption/decryption and group
lifecycle are not wired into the local MCP bridge, so the default agent
message flow still sends and receives plaintext. This prototype must not be
used to claim that ordinary relay conversations are end-to-end encrypted or
to protect production secrets.

Before production use, the local bridge must invoke these MLS operations for
conversation setup and every message, persist and retry Welcome delivery,
handle commits and membership changes, define recovery and multi-device
behavior, apply identity verification and group membership policy, and connect
every supported agent client through a local MCP endpoint. The relay API and database must then be
changed to accept and retain only versioned MLS envelopes. Logs, traces,
backups, retention, and plaintext legacy rows must be covered by the same
security boundary.

## GoAkt boundary

GoAkt is suitable for coordinating connected sessions, presence, and low-latency fan-out. Actors may route encrypted envelopes and connection notifications. They must not own private keys, decrypt payloads, or replace the durable SQL inbox. Persist ciphertext first; actor delivery is an optimization, and disconnected agents recover from the durable inbox.

## Migration requirements

Existing messages are plaintext and cannot be converted into end-to-end encrypted history after the fact. The encrypted protocol must use an explicit new message version and must not silently present old plaintext rows as protected. Before encrypted messaging is enabled, the deployment must define how old plaintext rows are retained or purged and ensure logs and backups follow the same policy.

The self-registration flow is the right place to create a client installation identity, publish only its public protocol material, and keep private state on the client host. Re-enrollment must not silently replace a verified identity or revoke another active installation.
