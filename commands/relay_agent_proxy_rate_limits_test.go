// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"testing"

	"app/internal/buildinfo"
)

// proxyWithTestLimits is a proxy command that asks for the test budgets.
func proxyWithTestLimits() *RelayAgentProxy {
	return &RelayAgentProxy{relayURL: "http://relay", installationID: "id", allowExperimentalPQMLS: true, testRateLimits: true}
}

// TestReleasedBuildsRefuseTestRateLimits keeps production at 10 per hour.
func TestReleasedBuildsRefuseTestRateLimits(t *testing.T) {
	original := buildinfo.Version
	t.Cleanup(func() { buildinfo.Version = original })
	buildinfo.Version = "1.0.0"
	if err := proxyWithTestLimits().validate(); err == nil {
		t.Fatal("a released build accepted --test-rate-limits")
	}
	buildinfo.Version = "dev"
	if err := proxyWithTestLimits().validate(); err != nil {
		t.Fatalf("a source build refused --test-rate-limits: %v", err)
	}
}
