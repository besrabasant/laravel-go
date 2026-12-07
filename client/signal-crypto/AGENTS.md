<!-- SPDX-License-Identifier: AGPL-3.0-only -->
<!-- Version: 1.0.0 -->

# Signal protocol adapter instructions

This directory is a separately licensed AGPL-3.0-only Rust component because
it links Signal's AGPL-only `libsignal-protocol` implementation. Keep the Go
relay and unrelated clients separately licensed under the repository's MIT
license. Do not copy Signal implementation source into this directory; depend
on an exact upstream revision and preserve its license notices.

The root `AGENTS.md` engineering rules still apply, except source files in this
directory must use `SPDX-License-Identifier: AGPL-3.0-only`. Keep the adapter
boundary process-separated from the Go relay and never pass plaintext or
private ratchet state to the relay. Do not present this component as supported
by Signal; upstream says its external non-Signal API is best-effort.

Treat protocol storage as sensitive state. Implement SQLCipher-backed stores,
OS credential-store keys, durable outboxes, pinned peer identities, and
fail-closed migration. Do not ship the in-memory stores used by the test
fixture. Do not claim post-quantum authentication from Signal's PQXDH: its
identity authentication is classical. Require explicit pin verification and
document a separate post-quantum identity-signature binding before making a
post-quantum authentication claim.
