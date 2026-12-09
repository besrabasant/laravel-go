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

// Peers asks which agents may message the newly connected apps.
func (prompt terminalPrompter) Peers(ctx context.Context, agents []setupwizard.Agent, preselected []int64) ([]int64, error) {
	chosen := slices.Clone(preselected)
	err := runSetupForm(ctx, agentSelectionField(agents, preselected, &chosen))
	return chosen, err
}

// FullTurnDirectory configures optional full-tool background runs.
func (prompt terminalPrompter) FullTurnDirectory(ctx context.Context, suggested string) (string, error) {
	prompt.c.Line("When no window answers in time, a background run replies. By default it can only use Agent Relay.")
	full, err := askFullTurnPermission(ctx)
	if err != nil || !full {
		return "", err
	}
	return askProjectDirectory(ctx, suggested)
}

// Done prints the setup summary.
func (prompt terminalPrompter) Done(lines []string) {
	for _, line := range lines {
		prompt.c.Success(line)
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

// clientOptions lists the found apps, all selected, with the name each joins as.
func clientOptions(found []setupwizard.Client) []huh.Option[relay.AgentClient] {
	options := make([]huh.Option[relay.AgentClient], 0, len(found))
	for _, client := range found {
		label := client.Label + " — joins as \"" + client.Name + "\""
		options = append(options, huh.NewOption(label, client.Kind).Selected(true))
	}
	return options
}

// clientSelectionField asks which found apps to connect.
func clientSelectionField(found []setupwizard.Client, selected *[]relay.AgentClient) *huh.MultiSelect[relay.AgentClient] {
	return huh.NewMultiSelect[relay.AgentClient]().Title("Connect which agent apps?").Options(clientOptions(found)...).Value(selected)
}

// agentOptions lists the relay's agents, with the preselected ones ticked.
func agentOptions(agents []setupwizard.Agent, selected []int64) []huh.Option[int64] {
	options := make([]huh.Option[int64], 0, len(agents))
	for _, agent := range agents {
		options = append(options, huh.NewOption(agent.Name, agent.ID).Selected(slices.Contains(selected, agent.ID)))
	}
	return options
}

// agentSelectionField asks which agents may message the new apps.
func agentSelectionField(agents []setupwizard.Agent, defaults []int64, selected *[]int64) *huh.MultiSelect[int64] {
	return huh.NewMultiSelect[int64]().Title("Which agents may message these apps in their open window?").
		Description("Their messages appear in your open session first. You can change this later by running setup again.").
		Options(agentOptions(agents, defaults)...).Value(selected)
}

// selectedClients keeps the found apps that were ticked, in their found order.
func selectedClients(found []setupwizard.Client, selected []relay.AgentClient) []setupwizard.Client {
	clients := make([]setupwizard.Client, 0, len(selected))
	for _, client := range found {
		if slices.Contains(selected, client.Kind) {
			clients = append(clients, client)
		}
	}
	return clients
}

// askFullTurnPermission asks whether background runs may use the normal tools.
func askFullTurnPermission(ctx context.Context) (bool, error) {
	full := false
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
