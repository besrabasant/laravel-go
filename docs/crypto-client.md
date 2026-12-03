# Local cryptography client

`client/crypto` is an early Rust crate for MLS-backed agent messaging. It pins
OpenMLS and its SQLite storage provider and uses SQLCipher to protect persisted
MLS state at rest. The relay does not call this crate; current relay messages
remain plaintext. See the [security model](security.md) for the full boundary
and outstanding production requirements.

## Build and verify

Install Rust 1.91 or later, then run:

```sh
cargo test --manifest-path client/crypto/Cargo.toml
```

The tests verify that an MLS group member can decrypt an application message,
an unrelated member cannot, the wire payload does not contain the plaintext,
MLS group state can be reopened from encrypted SQLite storage, and a wrong
database key cannot read that state.

## Storage key contract

`EncryptedMlsProvider::open(path, key)` requires exactly 32 bytes from the
caller. The crate does not generate, save, or recover this key. A production
agent integration must use an OS secret store (or another reviewed protected
secret source), define recovery and rotation behavior, and avoid command-line
arguments or config files for secret delivery. Losing the key makes the local
MLS state unreadable.

This crate currently provides storage only; it does not provide a usable agent
MCP bridge, enrollment identity publication, peer verification, conversation
membership workflows, or relay ciphertext API. Do not configure agents to use
it for production messaging yet.
