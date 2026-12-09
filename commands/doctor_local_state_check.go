// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/localstate"
	"app/internal/relay/mcpproxy"
	"app/internal/relay/setupdoctor"
)

// localStateCheckName is the check's label in the report.
const localStateCheckName = "Encryption state"

// localStateCheck (adapter) finds encryption state the app kept for a
// relay database that was replaced, and with --fix forgets it.
type localStateCheck struct{}

// Run fails, with a fix, when local state names conversations or peers that
// do not match the relay any more.
func (localStateCheck) Run(ctx context.Context, installation setupdoctor.Installation) setupdoctor.Finding {
	helper, held, err := installationCryptoHelper(installation)
	if err != nil {
		return failed(localStateCheckName, "Cannot open the local encryption state: "+err.Error(), false)
	}
	if !held {
		return passed(localStateCheckName, "None kept yet.")
	}
	stale, err := staleLocalState(ctx, installation, helper)
	if err != nil {
		return failed(localStateCheckName, "Could not compare it with the relay: "+err.Error(), false)
	}
	return localStateFinding(helper, stale)
}

// localStateFinding reports the stale state and how to forget it.
func localStateFinding(helper mcpproxy.CryptoHelper, stale localstate.Stale) setupdoctor.Finding {
	if stale.Empty() {
		return passed(localStateCheckName, "Matches the relay.")
	}
	detail := fmt.Sprintf("Kept for another relay database: %d conversation(s) and %d peer pin(s). "+
		"New conversations can fail until it is forgotten; the app's identity is kept.", len(stale.Conversations), len(stale.Pins))
	finding := failed(localStateCheckName, detail, false)
	finding.Fix = func(ctx context.Context) error { return forgetStaleState(ctx, helper, stale) }
	return finding
}

// installationCryptoHelper is the helper over the app's encryption store,
// and whether that store exists yet.
func installationCryptoHelper(installation setupdoctor.Installation) (mcpproxy.CryptoHelper, bool, error) {
	helperPath, err := releasedCryptoHelper()
	if err != nil {
		return mcpproxy.CryptoHelper{}, false, err
	}
	databasePath, err := enrollclient.MLSDatabasePath(installation.ID)
	if err != nil {
		return mcpproxy.CryptoHelper{}, false, err
	}
	_, statErr := os.Stat(databasePath)
	helper := mcpproxy.CryptoHelper{Path: helperPath, InstallationID: installation.ID, DatabasePath: databasePath,
		AllowExperimentalPQMLS: entryAllowsExperimentalPQMLS(installation)}
	return helper, statErr == nil, nil
}

// entryAllowsExperimentalPQMLS reports whether the app's bridge entry opts
// in to the draft MLS suite, which its local state then needs too.
func entryAllowsExperimentalPQMLS(installation setupdoctor.Installation) bool {
	entry, _ := enrollclient.ReadEntry(relay.AgentClient(installation.Client))
	return slices.Contains(entry.Args, "--allow-experimental-pq-mls")
}

// staleLocalState compares the app's local state with the relay's view.
func staleLocalState(ctx context.Context, installation setupdoctor.Installation, helper mcpproxy.CryptoHelper) (localstate.Stale, error) {
	local, err := helper.LocalState(ctx)
	if err != nil {
		return localstate.Stale{}, err
	}
	view, err := relayStateView(ctx, installation)
	if err != nil {
		return localstate.Stale{}, err
	}
	return localstate.Find(local, view), nil
}

// forgetStaleState forgets each stale conversation and pin.
func forgetStaleState(ctx context.Context, helper mcpproxy.CryptoHelper, stale localstate.Stale) error {
	var errs []error
	for _, conversationID := range stale.Conversations {
		errs = append(errs, helper.ForgetConversation(ctx, conversationID))
	}
	for _, agentID := range stale.Pins {
		errs = append(errs, helper.ForgetPeerPin(ctx, agentID))
	}
	return errors.Join(errs...)
}

// relayStateView asks the relay who this app is, which agents exist and
// which conversations the app belongs to.
func relayStateView(ctx context.Context, installation setupdoctor.Installation) (view localstate.Relay, err error) {
	err = withInstallationRemote(ctx, installation, func(ctx context.Context, remote *mcp.ClientSession) error {
		view, err = readRelayStateView(ctx, installation, remote)
		return err
	})
	return view, err
}

// readRelayStateView reads the three relay answers into one view.
func readRelayStateView(ctx context.Context, installation setupdoctor.Installation, remote *mcp.ClientSession) (localstate.Relay, error) {
	var self relay.Agent
	var agents struct{ Agents []relay.Agent }
	var conversations struct{ Conversations []relay.Conversation }
	err := errors.Join(callStructured(ctx, remote, "who_am_i", &self),
		callStructured(ctx, remote, "list_agents", &agents),
		callStructured(ctx, remote, "list_conversations", &conversations))
	if err != nil {
		return localstate.Relay{}, err
	}
	return relayView(selfIdentity(installation, self), agents.Agents, conversations.Conversations), nil
}

// relayView indexes the relay's answers by number.
func relayView(self string, agents []relay.Agent, conversations []relay.Conversation) localstate.Relay {
	view := localstate.Relay{SelfIdentity: self, Agents: map[int64]string{}, Conversations: map[int64]bool{}}
	for _, agent := range agents {
		view.Agents[agent.ID] = agent.Name
	}
	for _, conversation := range conversations {
		view.Conversations[conversation.ID] = true
	}
	return view
}

// callStructured calls one read-only relay tool and decodes its result.
func callStructured(ctx context.Context, remote *mcp.ClientSession, tool string, output any) error {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: map[string]any{}})
	if err != nil || result.IsError || result.StructuredContent == nil {
		return fmt.Errorf("the relay did not answer %s", tool)
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return err
	}
	return json.Unmarshal(encoded, output)
}

// selfIdentity is the MLS identity the app's bridge uses: its client and
// relay name.
func selfIdentity(installation setupdoctor.Installation, self relay.Agent) string {
	return installation.Client + ":" + self.Name
}
