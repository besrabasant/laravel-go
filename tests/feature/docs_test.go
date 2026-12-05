// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"testing"

	"app/tests"
)

func TestRepositoryDocumentationIsServedByTheApplication(t *testing.T) {
	client := tests.NewTestClient(t)

	client.Get("/docs").AssertOK().AssertSee("Agent Relay").AssertSee("MCP Streamable HTTP")
	client.Get("/docs/architecture").AssertOK().AssertSee("hexagonal architecture").AssertSee("GoAkt decision")
	client.Get("/docs/unknown").AssertNotFound()
}
