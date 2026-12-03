package feature_test

import (
	"testing"

	"app/tests"
)

func TestRepositoryDocumentationIsServedByTheApplication(t *testing.T) {
	client := tests.New(t)

	client.Get("/docs").AssertOK().AssertSee("Agent Relay").AssertSee("MCP Streamable HTTP")
	client.Get("/docs/architecture").AssertOK().AssertSee("hexagonal architecture").AssertSee("GoAkt decision")
	client.Get("/docs/unknown").AssertNotFound()
}
