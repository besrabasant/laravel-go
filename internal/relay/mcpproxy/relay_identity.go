// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// relayAgentNames reads names from the authenticated directory, not user-supplied arguments.
func relayAgentNames(ctx context.Context, remote *mcp.ClientSession) (map[int64]string, error) {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: "list_agents", Arguments: map[string]any{}})
	if err != nil {
		return nil, err
	}
	if result.IsError || result.StructuredContent == nil {
		return nil, errors.New("relay did not return its authenticated agent directory")
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return nil, fmt.Errorf("encode relay agent directory: %w", err)
	}
	return decodeRelayAgentNames(encoded)
}

// decodeRelayAgentNames rejects invalid identities before they can authorize peer operations.
func decodeRelayAgentNames(encoded []byte) (map[int64]string, error) {
	var output relayAgentDirectory
	if err := json.Unmarshal(encoded, &output); err != nil {
		return nil, fmt.Errorf("decode relay agent directory: %w", err)
	}
	return validateRelayAgentNames(output.Agents)
}

// relayAgentDirectory mirrors the authenticated list_agents response.
type relayAgentDirectory struct {
	Agents []relayAgentRecord `json:"agents"`
}

// relayAgentRecord carries the relay-assigned identity used for peer verification.
type relayAgentRecord struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// validateRelayAgentNames rejects invalid identities before peer operations use them.
func validateRelayAgentNames(agents []relayAgentRecord) (map[int64]string, error) {
	resultNames := make(map[int64]string, len(agents))
	for _, agent := range agents {
		if agent.ID <= 0 || strings.TrimSpace(agent.Name) == "" {
			return nil, errors.New("relay returned an invalid agent identity")
		}
		resultNames[agent.ID] = agent.Name
	}
	return resultNames, nil
}
