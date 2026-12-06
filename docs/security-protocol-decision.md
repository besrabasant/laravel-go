<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Post-quantum protocol adoption decision

Status: Signal integration approved; adapter implementation is in progress.

## Recommendation

Evaluate Signal's deployed PQXDH and Triple Ratchet implementation (`libsignal`)
as the replacement for the provisional PQ MLS suite. Keep the Go relay as the
opaque ciphertext hub. Use authenticated per-agent sessions for direct chats;
evaluate pairwise encrypted fan-out and sender-key rotation for rooms instead
of claiming that Signal's pairwise Triple Ratchet is a PQ MLS group protocol.
Preserve the existing enrollment identity pin as an explicit first-contact
trust check, and add a post-quantum signed identity binding before making any
post-quantum authentication claim.

This is the approved migration direction, not yet the active relay protocol.
Signal's PQXDH specification explicitly says its mutual authentication relies
on classical discrete-log security. The application must retain out-of-band
identity verification and must separately establish whether a post-quantum
signature can authenticate the agent's pinned identity and group membership
changes. Signal's Triple Ratchet adds an ML-KEM ratchet to the Double Ratchet
and Signal reports it in production rollout; that does not establish PQ MLS
interoperability or PQ group membership semantics.

## Candidate comparison

| Candidate | Evidence and fit | Integration cost and remaining gap |
| --- | --- | --- |
| Signal `libsignal` | Deployed Signal Protocol; Signal describes PQXDH and its Triple Ratchet (Double Ratchet plus SPQR) using ML-KEM. The wire design is suitable for asynchronous pairwise delivery through an opaque relay. | AGPL-3.0-only is accepted for the isolated client component; distribution notices and corresponding-source obligations must be implemented before release. Signal documents PQXDH authentication as classical. The Triple Ratchet announcement does not specify PQ protection for group membership or prove an MLS-compatible group protocol. Implement prekey publication/consumption, persistent ratchet state, per-recipient delivery, group fan-out/rekey, identity binding, retries and cross-version migration. |
| SimpleX `simplexmq` | Existing production messaging implementation describes Double Ratchet augmented with SNTRUP761, post-quantum forward secrecy, and pairwise ratchets in groups. | Its protocol includes its own queue server and agent APIs; adopting it while retaining this Go relay as the hub requires a transport-protocol adapter or a much broader server replacement. Upstream code is AGPL-3.0. The reviewed protocol uses SNTRUP761 rather than NIST ML-KEM and does not remove the need to verify identity and room-membership guarantees. |
| OpenMLS PQ draft | Fits the existing group state, relay, local SQLCipher provider, and membership Commit workflow. | The suite is still draft-only with a provisional code point, and the current independent implementation pair failed Welcome interoperability. It cannot meet the requested “already used in production” criterion today. |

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
relay, group removal, or live agent communication.

Signal's Cargo workspace requires Rust 1.93.1 and exposes a non-bridge Rust
crate from its monorepo rather than a stable standalone release. Its maintainers
describe non-Signal API compatibility as best-effort and use outside Signal as
unsupported. Pinning the source revision gives reproducible builds but makes
Agent Relay responsible for API review and upgrades. The implementation remains
separately licensed AGPL-3.0-only under `client/signal-crypto`; do not combine
that binary into the MIT Go relay.

## Migration gates

1. Integrate the adapter and its SQLCipher stores with the Go bridge behind an
   explicit protocol version; keep the current OpenMLS path isolated for existing
   conversations during a reviewed one-way migration.
2. Connect the local transactional outbox to relay submission and acceptance,
   then verify exact-ciphertext retries and receiver acknowledgement after a
   crash and restart.
3. Specify agent identity binding, out-of-band verification, key rotation,
   and group membership authorization. Do not treat successful PQ key exchange
   as identity authentication.
4. Specify room semantics using per-agent pairwise sessions or a separately
   reviewed group protocol. Test removal, stale messages, offline recovery,
   replay, concurrency, and sender-key rotation across independently built
   clients.
5. Design an explicit one-way migration from existing MLS groups. Do not reuse
   MLS state as Signal ratchet state or silently fall back between protocols.
6. Verify interoperable message and key-package/prekey vectors, persistence
   crash recovery, license notices, and supported-platform builds before
   enabling the new protocol by default.

## Sources

- [Signal PQXDH specification](https://signal.org/docs/specifications/pqxdh/)
- [Signal post-quantum ratchet announcement](https://signal.org/blog/spqr/)
- [`libsignal` source and license](https://github.com/signalapp/libsignal)
- [SimpleX security model](https://github.com/simplex-chat/simplexmq/blob/stable/protocol/security.md)
- [SimpleX PQ double-ratchet design](https://github.com/simplex-chat/simplexmq/blob/stable/protocol/pqdr.md)
- [IANA MLS cipher-suite registry](https://www.iana.org/assignments/mls)

Reviewed 2026-12-06. Recheck upstream versions, license terms, security
advisories, and protocol rollout state before implementation or release.
