#!/bin/sh
# SPDX-License-Identifier: MIT
# Version: 1.0.0
#
# Installs the newest Agent Relay release on Linux or macOS:
#   curl -fsSL https://raw.githubusercontent.com/besrabasant/laravel-go/0.x/scripts/install.sh | sh
# It downloads this platform's archive, checks it against the release's
# SHA256SUMS, and puts agent-relay and its MLS helper in ~/.local/bin.
# When a person is at the terminal it then runs agent-relay setup.
# Optional: AGENT_RELAY_VERSION=1.2.0 pins a release; AGENT_RELAY_BIN_DIR
# changes the folder; AGENT_RELAY_NO_SETUP=1 skips the setup step.

set -eu

repository="${AGENT_RELAY_REPOSITORY:-besrabasant/laravel-go}"
bin_dir="${AGENT_RELAY_BIN_DIR:-$HOME/.local/bin}"
version="${AGENT_RELAY_VERSION:-}"
download_base="${AGENT_RELAY_DOWNLOAD_BASE:-https://github.com/$repository/releases/download}"

fail() {
    printf 'agent-relay install: %s\n' "$1" >&2
    exit 1
}

require() {
    command -v "$1" >/dev/null 2>&1 || fail "$1 is required"
}

platform_os() {
    case "$(uname -s)" in
        Linux) echo linux ;;
        Darwin) echo darwin ;;
        *) fail "this script supports Linux and macOS; on Windows download the .zip from https://github.com/$repository/releases" ;;
    esac
}

platform_arch() {
    case "$(uname -m)" in
        x86_64 | amd64) echo amd64 ;;
        aarch64 | arm64) echo arm64 ;;
        *) fail "no release is built for $(uname -m)" ;;
    esac
}

latest_version() {
    final_url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$repository/releases/latest")" ||
        fail "could not reach GitHub"
    case "$final_url" in
        */tag/v*) echo "${final_url##*/tag/v}" ;;
        *) fail "no Agent Relay release is published at github.com/$repository yet (to install a pre-release, set AGENT_RELAY_VERSION, for example AGENT_RELAY_VERSION=1.2.0-rc.1)" ;;
    esac
}

sha256_of() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | cut -d ' ' -f 1
    else
        shasum -a 256 "$1" | cut -d ' ' -f 1
    fi
}

verify() {
    expected="$(awk -v name="$2" '$2 == name || $2 == "*" name { print $1 }' "$1")"
    [ -n "$expected" ] || fail "the release's SHA256SUMS has no line for $2"
    [ "$expected" = "$(sha256_of "$3")" ] || fail "the download does not match the release's SHA256SUMS; nothing was installed"
}

place() {
    mkdir -p "$bin_dir"
    for program in agent-relay agent-relay-crypto; do
        cp "$1/$program" "$bin_dir/$program.new"
        chmod 755 "$bin_dir/$program.new"
        mv -f "$bin_dir/$program.new" "$bin_dir/$program"
    done
}

main() {
    require curl
    require tar
    os="$(platform_os)"
    arch="$(platform_arch)"
    [ -n "$version" ] || version="$(latest_version)"
    name="agent-relay_${version}_${os}_${arch}"
    work="$(mktemp -d)"
    trap 'rm -rf "$work"' EXIT
    curl -fsSL -o "$work/$name.tar.gz" "$download_base/v$version/$name.tar.gz" || fail "no $name.tar.gz in release v$version"
    curl -fsSL -o "$work/SHA256SUMS" "$download_base/v$version/SHA256SUMS" || fail "release v$version has no SHA256SUMS"
    verify "$work/SHA256SUMS" "$name.tar.gz" "$work/$name.tar.gz"
    tar -xzf "$work/$name.tar.gz" -C "$work"
    place "$work/$name"
    printf 'Installed Agent Relay %s in %s.\n' "$version" "$bin_dir"
    case ":$PATH:" in
        *":$bin_dir:"*) ;;
        *) printf 'Add %s to your PATH to run agent-relay by name.\n' "$bin_dir" ;;
    esac
    run_setup
}

# has_terminal reports whether a person can answer questions: output goes
# to a terminal and the controlling terminal opens (stdin may be curl's pipe).
has_terminal() {
    [ -t 1 ] && [ -r /dev/tty ] && (: </dev/tty) 2>/dev/null
}

run_setup() {
    if [ -n "${AGENT_RELAY_NO_SETUP:-}" ] || ! has_terminal; then
        printf 'Next, run: agent-relay setup\n'
        return
    fi
    printf 'Starting agent-relay setup.\n'
    "$bin_dir/agent-relay" setup </dev/tty ||
        printf 'Setup did not finish. Run it again with: agent-relay setup\n'
}

main "$@"
