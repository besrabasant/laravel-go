<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Development conventions

These conventions apply to authored first-party files and are part of the repository's review checklist. The repository root `AGENTS.md` is the canonical contributor instruction. The reusable checklist lives at `.agents/skills/source-documentation/SKILL.md` in the repository.

The conventions apply repository-wide to maintained first-party code, including tests and integration packages. Generated files, dependency lockfiles, binaries, and third-party or vendored code are exempt. Bring existing code into compliance when materially refactoring it, and do not add new violations.

## Source metadata

Put a valid `SPDX-License-Identifier: MIT` and a separate `Version: 1.0.0` comment near the top of each first-party source file created or materially edited. `Version` is project metadata, not an SPDX tag. The root `VERSION` file is the project's release version. Use syntax supported by the file format and preserve required interpreter lines. Do not add headers to generated output, dependency lockfiles, binaries, vendored or third-party source, or formats that reject comments.

Run this check before submitting a change:

```sh
python3 scripts/check_source_metadata.py
```

## Comments and documentation

Add a native doc comment for every package or module, type, component, function, method, and meaningful constant or field you create or materially change. Explain the contract, intent, invariants, security or protocol assumptions, and non-obvious failure behavior. Do not narrate syntax or restate the declaration. Add an accurate, concise example when it helps a caller use a public API, configuration field, protocol frame, or command safely.

## Routine size

Keep every function, method, closure, and other routine you create or materially refactor to at most 15 executable lines in its body. Exclude its signature, blank lines, and comments from the count. Split longer routines into cohesive helpers with clear names and inputs. Avoid trivial wrappers created only to satisfy the limit. Document a narrow exception for generated code or an unavoidable language construct.

## Constructor names

Give constructors descriptive, type-specific names. In Go, use names such as `NewRelayService`, `NewMCPServer`, or `NewSQLStore`, never generic `New`. In Rust and other languages, include the component name in reusable or public constructor APIs rather than using a context-free `new`. Update first-party call sites when renaming and preserve public compatibility intentionally.

## Context propagation

Use language-native context, cancellation, and tracing. Extend them with typed application data only where propagation is needed. Go code passes and preserves `context.Context`, uses private typed keys with typed accessors, and never stores values under strings. Rust code uses a small explicit context struct or task-local values that compose with Tokio cancellation/tracing. TypeScript uses typed request context or `AsyncLocalStorage` for values that must cross async calls. Avoid reimplementing standard context interfaces; document added values and their scope.

## File size and component boundaries

Keep each authored source file at or below 200 code lines, excluding blank and comment-only lines. Keep a cohesive component in one file while it fits. Split an oversized component into smaller, composable files by responsibility, and keep related logic together instead of scattering it across arbitrary files. Composability also means extracting genuinely shared behavior behind clear contracts so multiple integrations can combine it without duplicating policy; add abstractions for real shared responsibilities or replaceable boundaries, not speculatively. When shared code has credible cross-project use, consider a portable Go package or Rust crate for the Agent Relay library ecosystem with a documented, versioned API and minimal application dependencies. Keep protocol cryptography in a separate, maintained upstream-backed component; do not enable it in the runtime until its interoperability and security gates are met.

## Releases

Push a `v<major>.<minor>.<patch>` tag (for example `v1.2.0`, or `v1.2.0-rc.1` for a pre-release) to publish a release. The `Release` workflow builds one archive per platform on that platform: Linux amd64 and arm64, macOS arm64 and amd64, and Windows amd64. Each holds `agent-relay`, the `agent-relay-crypto` MLS helper and the licence. `scripts/package-release.sh <version>` is the build step; it stamps the version into the binary (`internal/buildinfo`), so a source build reports `dev`. The publish job adds `SHA256SUMS` and creates the GitHub release.

`scripts/install.sh` and `agent-relay update` both refuse an archive that does not match `SHA256SUMS`, download only over HTTPS, and install into `~/.local/bin` (`%LOCALAPPDATA%\Programs\AgentRelay` on Windows), the folder enrollment uses. `update` puts the new helper beside the bridge and installs it where bridges run it; running bridges keep the old program until their app restarts. The checksums come from the same release as the archives, so they guard against corrupt or partial downloads, not against a compromised release.

## Standalone server

A release binary carries the built web interface (`-tags release`, from `internal/webassets`), so it serves with no checkout. When the binary runs outside a source checkout, with no `.env` in the working folder and no `APP_KEY` in the environment, `internal/standalone` uses the data folder: `serve` writes its `.env` on first start (production settings, generated key, SQLite in the folder, sync queue), unpacks the web interface when the build's version changed, and applies migrations before serving; every other command loads that `.env` and uses the folder as `APP_BASE_PATH` when it exists, without changing the working directory. A deployment that supplies its own configuration, such as the systemd unit's environment file, keeps the normal path. The `Dockerfile` builds the same binary and keeps the data folder in the `/data` volume.

