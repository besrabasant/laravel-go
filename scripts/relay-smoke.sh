#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Version: 1.0.0

set -euo pipefail

relay_url="${RELAY_BASE_URL:-http://127.0.0.1:8000}"

# assert_status checks one HTTP endpoint without printing response content.
assert_status() {
    local path="$1"
    local expected="$2"
    local actual

    actual="$(curl --silent --show-error --max-time 5 --output /dev/null --write-out '%{http_code}' "${relay_url}${path}")"
    if [[ "$actual" != "$expected" ]]; then
        printf 'FAIL %s: expected HTTP %s, received %s\n' "$path" "$expected" "$actual" >&2
        return 1
    fi
    printf 'PASS %s: HTTP %s\n' "$path" "$actual"
}

assert_status "/up" "200"
assert_status "/relay" "200"
assert_status "/mcp" "401"

go test ./tests/feature -run 'TestAgentsExchangeMessagesWithAtLeastOnceAcknowledgements|TestEncryptedMessagesAreStoredAsOpaqueCiphertext|TestMCPExposesAuthenticatedRelayTools|TestRelayDashboardShowsMetadataWithoutMessageContents'

printf '\nLocal preflight passed. Continue with docs/testing-relay.md for a live encrypted agent round trip.\n'
