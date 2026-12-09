// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"charm.land/huh/v2"
	"go.laravel.com/console"

	"app/internal/relay"
	"app/internal/relay/setupwizard"
)

// terminalPrompter (adapter) asks setup questions with Bubble Tea forms.
type terminalPrompter struct {
	c *console.Console
}

// RelayURL asks for the relay address and validates its enrollment endpoint.
func (prompt terminalPrompter) RelayURL(ctx context.Context, suggested string) (string, error) {
	answer := suggested
	err := runSetupForm(ctx, huh.NewInput().Title("Relay address").Description("The address of your Agent Relay server").Value(&answer).Validate(validateRelayURL))
	if err != nil {
		return "", err
	}
	return enrollmentBaseURL(answer)
}

// Clients asks which detected agent apps to connect; all start selected.
func (prompt terminalPrompter) Clients(ctx context.Context, found []setupwizard.Client) ([]setupwizard.Client, error) {
	chosen := make([]relay.AgentClient, 0, len(found))
	err := runSetupForm(ctx, clientSelectionField(found, &chosen))
	return selectedClients(found, chosen), err
}

// AcceptDraftMLS explains the experimental suite once and asks.
func (prompt terminalPrompter) AcceptDraftMLS(ctx context.Context) (bool, error) {
	prompt.c.Line("Messages between agents are end-to-end encrypted with MLS. Agent Relay uses a post-quantum")
	prompt.c.Line("MLS suite that is still an IETF draft: fine for development and trials, but not certified for")
	prompt.c.Line("production compliance. Your choice is saved, and you are not asked again.")
	accepted := false
	field := huh.NewConfirm().Title("Use this experimental encryption suite?").Affirmative("Yes").Negative("No").Value(&accepted)
	err := runSetupForm(ctx, field)
	return accepted, err
}

// AwaitApproval shows the single enrollment code and where to approve it.
func (prompt terminalPrompter) AwaitApproval(code, approveURL string) {
	prompt.c.Successf("Pairing code: %s", code)
	if approveURL != "" {
		prompt.c.Linef("Approve it on the relay: open %s, type the code and press Approve. Or:", approveURL)
	}
	prompt.c.Linef("On the relay host, run: agent-relay relay:enrollment:approve --code %s", code)
	prompt.c.Linef("(Docker: docker compose exec relay /agent-relay relay:enrollment:approve --code %s)", code)
	prompt.c.Line("Waiting for approval (up to 15 minutes; Ctrl+C cancels)...")
}

// Reconnect asks which apps set up for this relay to enroll again as new
// agents; none is ticked, because a new agent gets a new ID its peers
// must add again.
func (prompt terminalPrompter) Reconnect(ctx context.Context, found setupwizard.Found) ([]setupwizard.Client, error) {
	chosen := make([]relay.AgentClient, 0, len(found.Connected)+len(found.Unchecked))
	err := runSetupForm(ctx, reconnectSelectionField(found, &chosen))
	return selectedClients(foundClients(found), chosen), err
}

// Peers asks which agents may message the newly connected apps.
func (prompt terminalPrompter) Peers(ctx context.Context, agents []setupwizard.Agent, preselected []int64) ([]int64, error) {
	chosen := slices.Clone(preselected)
	err := runSetupForm(ctx, agentSelectionField(agents, preselected, &chosen))
	return chosen, err
}

// WorkPeers asks which of the offered agents may also assign work, with
// the preselected ones ticked.
func (prompt terminalPrompter) WorkPeers(ctx context.Context, offered []setupwizard.Agent, preselected []int64) ([]int64, error) {
	chosen := slices.Clone(preselected)
	err := runSetupForm(ctx, workPeerSelectionField(offered, preselected, &chosen))
	return chosen, err
}

// FullTurnDirectory configures optional full-tool background runs; on
// answers "yes" by default.
func (prompt terminalPrompter) FullTurnDirectory(ctx context.Context, suggested string, on bool) (string, error) {
	prompt.c.Line("When no window answers in time, a background run replies. By default it can only use Agent Relay.")
	full, err := askFullTurnPermission(ctx, on)
	if err != nil || !full {
		return "", err
	}
	return askProjectDirectory(ctx, suggested)
}

// Done prints the setup summary: what was set up, the problems the checks
// found, and what to restart.
func (prompt terminalPrompter) Done(summary setupwizard.Summary) {
	for _, line := range summary.Done {
		prompt.c.Success(line)
	}
	for _, problem := range summary.Problems {
		prompt.c.Warn(problem)
	}
	if summary.Next != "" {
		prompt.c.Info(summary.Next)
	}
}

// runSetupForm shows one form on the terminal and waits for it to be submitted.
func runSetupForm(ctx context.Context, fields ...huh.Field) error {
	return huh.NewForm(huh.NewGroup(fields...)).WithInput(os.Stdin).WithOutput(os.Stderr).RunWithContext(ctx)
}

// validateRelayURL accepts an address the enrollment endpoint can be derived from.
func validateRelayURL(value string) error {
	_, err := enrollmentBaseURL(value)
	return err
}

// askFullTurnPermission asks whether background runs may use the normal
// tools, starting from the given answer.
func askFullTurnPermission(ctx context.Context, full bool) (bool, error) {
	field := huh.NewConfirm().Title("Let those background runs use your normal tools in a project folder?").Affirmative("Yes").Negative("No").Value(&full)
	err := runSetupForm(ctx, field)
	return full, err
}

// askProjectDirectory asks for the folder full background runs work in.
func askProjectDirectory(ctx context.Context, suggested string) (string, error) {
	directory := suggested
	field := huh.NewInput().Title("Project folder").Value(&directory).Validate(existingAbsoluteDirectory)
	if err := runSetupForm(ctx, field); err != nil {
		return "", err
	}
	return directory, nil
}

// existingAbsoluteDirectory accepts an absolute path to an existing folder.
func existingAbsoluteDirectory(path string) error {
	info, err := os.Stat(path)
	if !filepath.IsAbs(path) || err != nil || !info.IsDir() {
		return errors.New("enter the full path of an existing folder")
	}
	return nil
}
