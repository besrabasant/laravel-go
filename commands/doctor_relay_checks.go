// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
	"app/internal/relay/setupdoctor"
)

// doctorProbeTimeout bounds each network check.
const doctorProbeTimeout = 10 * time.Second

// tokenCheck (adapter) finds the app's token in the OS credential store.
type tokenCheck struct{}

// Run fails and blocks when the token is missing.
func (tokenCheck) Run(_ context.Context, installation setupdoctor.Installation) setupdoctor.Finding {
	if _, err := enrollclient.LoadToken(enrollclient.SystemCredentialStore{}, installation.ID); err != nil {
		return failed("Token", "This app's relay token is not in the OS credential store. Run agent-relay setup.", true)
	}
	return passed("Token", "Stored in the OS credential store.")
}

// relayCheck (adapter) checks the relay in the entry answers.
type relayCheck struct{}

// Run fails and blocks when the relay is unreachable.
func (relayCheck) Run(ctx context.Context, installation setupdoctor.Installation) setupdoctor.Finding {
	relayURL := entryRelayURL(installation)
	ctx, cancel := context.WithTimeout(ctx, doctorProbeTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(relayURL, "/")+"/api/version", nil)
	if err == nil {
		var response *http.Response
		if response, err = http.DefaultClient.Do(request); err == nil {
			response.Body.Close()
			return passed("Relay", relayURL+" answers.")
		}
	}
	return failed("Relay", "Cannot reach "+quoted(relayURL)+". Start the relay or check the address.", true)
}

// acceptedCheck (adapter) checks the relay accepts the app's token.
type acceptedCheck struct{}

// Run fails when the relay refuses the token.
func (acceptedCheck) Run(ctx context.Context, installation setupdoctor.Installation) setupdoctor.Finding {
	ctx, cancel := context.WithTimeout(ctx, doctorProbeTimeout)
	defer cancel()
	token, _ := enrollclient.LoadToken(enrollclient.SystemCredentialStore{}, installation.ID)
	remote, err := mcpproxy.ConnectRemote(ctx, entryRelayURL(installation), token)
	if err == nil {
		defer remote.Close()
		_, err = remote.CallTool(ctx, &mcp.CallToolParams{Name: "who_am_i", Arguments: map[string]any{}})
	}
	if err != nil {
		return failed("Relay access", "The relay did not accept this app's token (it may have been revoked). Run agent-relay setup.", true)
	}
	return passed("Relay access", "Accepted.")
}

// entryRelayURL is the --url value of the app's entry.
func entryRelayURL(installation setupdoctor.Installation) string {
	entry, _ := enrollclient.ReadEntry(relay.AgentClient(installation.Client))
	return urlArgument(entry.Args)
}

// urlArgument is the value of --url in args, given as --url=x or --url x.
func urlArgument(args []string) string {
	for index, argument := range args {
		if value, ok := strings.CutPrefix(argument, "--url="); ok {
			return value
		}
		if argument == "--url" && index+1 < len(args) {
			return args[index+1]
		}
	}
	return ""
}
