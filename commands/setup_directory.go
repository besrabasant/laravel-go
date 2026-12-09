// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/mcpproxy"
	"app/internal/relay/setupwizard"
)

// relayDirectory (adapter) lists the relay's agents with list_agents.
type relayDirectory struct{}

// Agents connects with the token and lists the agents.
func (relayDirectory) Agents(ctx context.Context, relayURL, token string) ([]setupwizard.Agent, error) {
	remote, err := mcpproxy.ConnectRemote(ctx, relayURL, token)
	if err != nil {
		return nil, err
	}
	defer remote.Close()
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: "list_agents", Arguments: map[string]any{}})
	if err != nil || result.IsError {
		return nil, errors.Join(err, errors.New("the relay did not list its agents"))
	}
	var listing struct {
		Agents []setupwizard.Agent `json:"agents"`
	}
	encoded, _ := json.Marshal(result.StructuredContent)
	return listing.Agents, json.Unmarshal(encoded, &listing)
}
