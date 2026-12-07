<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# PQ MLS interoperability probe

This test-only probe exercises a Go MLS implementation against the OpenMLS
0.10 release candidate. It checks Go KeyPackage validation, Rust Welcome
generation, Go Welcome joining, and application messages in both directions.
It is deliberately excluded from the runtime and does not make either library
or the current draft suite production-ready.

The probe uses OpenMLS `0.10.0-rc.1` with PQ draft support and the pinned Go
module revision shown in `go/go.mod`. Both implementations use provisional MLS
suite assignments. The IETF PQ MLS ciphersuite is still a draft; the OpenMLS
release candidate is incompatible with 0.9.x persisted groups. Keep this probe
as compatibility evidence only until a stable library and final IANA assignment
are available.

Run it from `client/interop/pq-mls/go`:

```sh
go run .
```

The Go driver launches Cargo for the Rust peer and uses a private process pipe.
No relay service, persistent database, or production credentials are involved.
