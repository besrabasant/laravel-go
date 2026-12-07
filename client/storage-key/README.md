<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Agent Relay storage-key

A small Rust crate shared by Agent Relay client libraries for provisioning and
loading SQLCipher keys through an injected credential provider. It keeps
key-generation, account validation, fixed-size conversion, and zeroization
policy in one place while each protocol client supplies a separate operating
system credential namespace.

## Usage

Implement `SecretStore` with a host credential manager, then call
`provision_storage_key` only when creating a new database and
`load_storage_key` when reopening an existing database. Do not provision a
replacement when an existing database cannot find its credential; doing so
would make the stored data unrecoverable.

The returned `[u8; 32]` is held in `Zeroizing`. The crate does not provide a
file-based fallback, backup mechanism, KMS implementation, or cross-process
initialization lock. Callers must serialize key provisioning for a given
installation and arrange reviewed backup/recovery separately.

## Compatibility

Cargo package version is `1.0.0`. This crate is currently repository-internal
(`publish = false`); the API is shared by the MLS and Signal clients. Breaking
changes before publication must update both consumers and their persistence
migration tests together. No compatibility promise is made to external
consumers until the crate is published.
