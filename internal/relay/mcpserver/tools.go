// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpserver

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// readOnlyAnnotations marks MCP tools that do not mutate relay state.
var readOnlyAnnotations = &mcp.ToolAnnotations{ReadOnlyHint: true}

// toolHandlers groups application operations exposed through MCP.
type toolHandlers struct {
	relay *relay.Service
}

// registerTools adds relay tools grouped by the resource each group manages.
func registerTools(server *mcp.Server, relayService *relay.Service) {
	handlers := toolHandlers{relay: relayService}
	registerIdentityTools(server, handlers)
	registerConversationTools(server, handlers)
	registerMessageTools(server, handlers)
	registerKeyPackageTools(server, handlers)
	registerSessionTools(server, handlers)
	registerSessionRequestTools(server, handlers)
	registerInboxTools(server, handlers)
}
