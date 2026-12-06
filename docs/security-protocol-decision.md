<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Post-quantum protocol adoption decision

Status: implementation blocked on a project-license decision.

## Recommendation

Evaluate Signal's deployed PQXDH and Triple Ratchet implementation (`libsignal`)
as the replacement for the provisional PQ MLS suite. Keep the Go relay as the
opaque ciphertext hub. Use authenticated per-agent sessions for direct chats;
evaluate pairwise encrypted fan-out and sender-key rotation for rooms instead
of claiming that Signal's pairwise Triple Ratchet is a PQ MLS group protocol.
Preserve the existing enrollment identity pin as an explicit first-contact
trust check, and add a post-quantum signed identity binding before making any
post-quantum authentication claim.

This is a candidate migration direction, not implemented protocol behavior.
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
| Signal `libsignal` | Deployed Signal Protocol; Signal describes PQXDH and its Triple Ratchet (Double Ratchet plus SPQR) using ML-KEM. The wire design is suitable for asynchronous pairwise delivery through an opaque relay. | AGPL-3.0-only upstream license; confirm distribution and hosted-service obligations before linking it into this MIT repository. Signal documents PQXDH authentication as classical. The Triple Ratchet announcement does not specify PQ protection for group membership or prove an MLS-compatible group protocol. Implement prekey publication/consumption, persistent ratchet state, per-recipient delivery, group fan-out/rekey, identity binding, retries and cross-version migration. |
| SimpleX `simplexmq` | Existing production messaging implementation describes Double Ratchet augmented with SNTRUP761, post-quantum forward secrecy, and pairwise ratchets in groups. | Its protocol includes its own queue server and agent APIs; adopting it while retaining this Go relay as the hub requires a transport-protocol adapter or a much broader server replacement. Upstream code is AGPL-3.0. The reviewed protocol uses SNTRUP761 rather than NIST ML-KEM and does not remove the need to verify identity and room-membership guarantees. |
| OpenMLS PQ draft | Fits the existing group state, relay, local SQLCipher provider, and membership Commit workflow. | The suite is still draft-only with a provisional code point, and the current independent implementation pair failed Welcome interoperability. It cannot meet the requested “already used in production” criterion today. |

## Migration gates

1. Resolve the AGPL-3.0 integration and distribution decision for `libsignal`.
2. Build a version-pinned adapter spike against the actual upstream Rust API;
   inventory crate visibility, storage traits, platform support, and required
   Signal-service assumptions before replacing OpenMLS state.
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
