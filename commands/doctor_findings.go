// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"strconv"
	"strings"

	"app/internal/relay/setupdoctor"
)

// passed is a passing finding.
func passed(check, detail string) setupdoctor.Finding {
	return setupdoctor.Finding{Check: check, Status: setupdoctor.Passed, Detail: detail}
}

// failed is a failing finding; blocks skips the later checks.
func failed(check, detail string, blocks bool) setupdoctor.Finding {
	return setupdoctor.Finding{Check: check, Status: setupdoctor.Failed, Detail: detail, Blocks: blocks}
}

// quoted shows a value, or "nothing" when empty.
func quoted(value string) string {
	if value == "" {
		return "nothing"
	}
	return strconv.Quote(value)
}

// compareText orders text for stable output.
func compareText(a, b string) int { return strings.Compare(a, b) }
