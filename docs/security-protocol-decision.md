<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Post-quantum protocol adoption decision

Status: Signal spike completed for evaluation; no replacement protocol is approved.

## Recommendation

Keep the current MLS bridge and opaque Go relay as the active architecture.
Do not migrate the runtime to `libsignal`: Signal documents that use outside
Signal is unsupported, and its standalone Rust API is best-effort. The isolated
adapter remains a reproducible evaluation spike, not an approved runtime or a
production migration. Its tests establish local storage and pairwise ratchet
behavior only; they do not establish relay interoperability, group semantics,
or production support.

The current MLS implementation already has out-of-band peer fingerprint
verification, durable membership removal, identity rotation, and local
ciphertext outboxes. Keep these features on the existing OpenMLS-backed path
while the protocol suite and independent interoperability gates remain open.
The current pure-PQ MLS suite uses a provisional code point and has a recorded
Welcome interoperability failure with the independently implemented Go peer.
It must remain explicitly experimental until the suite is finalized, registered,
and interoperable.

Signal's PQXDH/Triple Ratchet remains useful as a comparison point: its deployed
protocol uses post-quantum ratcheting for pairwise sessions, but the PQXDH
specification states that mutual authentication relies on classical discrete-
log security. Signal's pairwise protocol also does not define this application's
MLS group membership and relay contracts. Neither the libsignal spike nor a
pairwise fan-out design satisfies the complete Agent Relay security goal.

## Candidate comparison

| Candidate | Evidence and fit | Integration cost and remaining gap |
| --- | --- | --- |
| Signal `libsignal` | Deployed by Signal and includes post-quantum ratcheting for pairwise sessions. The isolated spike verifies local SQLCipher storage, pins, and pairwise request/reply across database reopen. | Signal says non-Signal use is unsupported; non-bridge Rust API compatibility is best-effort. AGPL-3.0-only distribution obligations apply. PQXDH authentication is classical, and the protocol does not define this relay's MLS group semantics. The spike is not a runtime choice. |
| SimpleX `simplexmq` | Existing production messaging implementation describes Double Ratchet augmented with SNTRUP761, post-quantum forward secrecy, and pairwise ratchets in groups. | Its protocol includes its own queue server and agent APIs; adopting it while retaining this Go relay as the hub requires a transport-protocol adapter or a much broader server replacement. Upstream code is AGPL-3.0. The reviewed protocol uses SNTRUP761 rather than NIST ML-KEM and does not remove the need to verify identity and room-membership guarantees. |
| OpenMLS PQ draft | Fits the existing group state, relay, local SQLCipher provider, and membership Commit workflow. Current runtime pins stable OpenMLS 0.9.2; a repeatable test-only probe passes with OpenMLS 0.10.0-rc.1 and the independent Go implementation. | The MLS PQ suite remains an Internet-Draft with no registered final code point. The active 0.9 runtime still fails Welcome interop; the passing candidate is a release candidate and cannot read 0.9.x PQ group state. |

## Integration spike evidence

The isolated Rust adapter pins `libsignal` commit
`10415b1cce9e96880e6c0161d0380ec133790efc` and builds with Rust 1.96. Its
SQLCipher store persists identity keypairs, prekeys, peer pins, ratchet
sessions, and sender-key records. It uses the separate MIT `client/storage-key`
package for zeroized SQLCipher key lifecycle and has a Signal-only OS credential
namespace. Tests perform a serialized two-client request/reply across database
reopen, require explicit peer pins, reject a wrong database key, and exercise
outbox commit, retry-byte preservation, idempotency conflicts, completion, and
rollback. The OS credential provider is wired but tests use an in-memory
credential backend. These checks verify the local library and storage boundary
only. They do not prove Go relay/MCP interoperation, delivery against a running
relay, group removal, or live agent communication. Signal's upstream README
states that use outside Signal is unsupported, so this spike is not an approved
production foundation even though Signal itself deploys the protocol.

Signal's Cargo workspace requires Rust 1.93.1 and exposes a non-bridge Rust
crate from its monorepo rather than a stable standalone release. Its maintainers
describe non-Signal API compatibility as best-effort and use outside Signal as
unsupported. Pinning the source revision gives reproducible builds but makes
Agent Relay responsible for API review and upgrades. The implementation remains
separately licensed AGPL-3.0-only under `client/signal-crypto`; do not combine
that binary into the MIT Go relay.

## Migration gates

1. Keep the OpenMLS MLS path active while its draft PQ suite is experimental;
   do not silently fall back between draft PQ and RFC 9420 cipher suites.
2. Recheck the IETF draft, IANA assignment, stable OpenMLS release, and Go/Rust
   independent implementation support before choosing a production upgrade.
3. Connect any selected protocol's local transactional outbox to relay
   submission and acceptance, then verify exact-ciphertext retries and receiver
   acknowledgement after a crash and restart.
4. Specify agent identity binding, out-of-band verification, key rotation, and
   group membership authorization. Do not treat successful PQ key exchange as
   identity authentication.
5. Specify room semantics using per-agent pairwise sessions or a separately
   reviewed group protocol. Test removal, stale messages, offline recovery,
   replay, concurrency, and sender-key rotation across independently built
   clients.
6. Design an explicit one-way migration from existing MLS groups. Do not reuse
   MLS state as Signal ratchet state or silently fall back between protocols.
7. Verify interoperable message and key-package/prekey vectors, persistence
   crash recovery, license notices, and supported-platform builds before
   enabling the new protocol by default.

## Sources

- [Signal PQXDH specification](https://signal.org/docs/specifications/pqxdh/)
- [Signal post-quantum ratchet announcement](https://signal.org/blog/spqr/)
- [`libsignal` source and license](https://github.com/signalapp/libsignal)
- [OpenMLS release changelog](https://github.com/openmls/openmls/blob/main/CHANGELOG.md)
- [IETF MLS PQ cipher-suite draft](https://datatracker.ietf.org/doc/draft-ietf-mls-pq-ciphersuites/)
- [SimpleX security model](https://github.com/simplex-chat/simplexmq/blob/stable/protocol/security.md)
- [SimpleX PQ double-ratchet design](https://github.com/simplex-chat/simplexmq/blob/stable/protocol/pqdr.md)
- [IANA MLS cipher-suite registry](https://www.iana.org/assignments/mls)

Reviewed 2026-12-06. Recheck upstream versions, license terms, security
advisories, and protocol rollout state before implementation or release.
