#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Version: 1.0.0
#
# Builds the release archive for the machine it runs on:
#   scripts/package-release.sh 1.2.0
# writes dist/agent-relay_1.2.0_<os>_<arch>.tar.gz (a .zip on Windows)
# holding agent-relay and the agent-relay-crypto MLS helper. CI runs it on
# each platform; it never cross-compiles the Rust helper.

set -euo pipefail

version="${1:?usage: scripts/package-release.sh <version without v>}"
root="$(cd "$(dirname "$0")/.." && pwd)"
goos="$(go env GOOS)"
goarch="$(go env GOARCH)"
suffix=""
[[ "$goos" == "windows" ]] && suffix=".exe"
name="agent-relay_${version}_${goos}_${goarch}"
stage="${root}/dist/${name}"

rm -rf "$stage" && mkdir -p "$stage"

cargo build --locked --release --manifest-path "${root}/client/crypto/Cargo.toml" --bin agent-relay-crypto
cp "${root}/client/crypto/target/release/agent-relay-crypto${suffix}" "${stage}/"

(cd "$root" && CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X app/internal/buildinfo.Version=${version}" \
    -o "${stage}/agent-relay${suffix}" .)
cp "${root}/LICENSE.md" "${stage}/"

cd "${root}/dist"
if [[ "$goos" == "windows" ]]; then
    7z a -tzip "${name}.zip" "$name" >/dev/null
    printf '%s\n' "dist/${name}.zip"
else
    tar -czf "${name}.tar.gz" "$name"
    printf '%s\n' "dist/${name}.tar.gz"
fi
