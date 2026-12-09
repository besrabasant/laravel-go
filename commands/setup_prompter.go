// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"go.laravel.com/console"

	"app/internal/relay"
	"app/internal/relay/setupwizard"
)

// consolePrompter (adapter) asks the person at the terminal.
type consolePrompter struct {
	c *console.Console
}

// RelayURL asks for the relay's address and checks it.
func (prompt consolePrompter) RelayURL(ctx context.Context, suggested string) (string, error) {
	answer, err := prompt.c.Ask(ctx, "Relay address", console.Default(suggested),
		console.Hint("The address of your Agent Relay server, for example https://relay.example.com"),
		console.Validate(func(value string) error { _, err := enrollmentBaseURL(value); return err }))
	if err != nil {
		return "", err
	}
	return enrollmentBaseURL(answer)
}

// Clients asks which of the found apps to connect; all are preselected.
func (prompt consolePrompter) Clients(ctx context.Context, found []setupwizard.Client) ([]setupwizard.Client, error) {
	items := make([]console.Item[relay.AgentClient], len(found))
	defaults := make([]any, len(found))
	for index, client := range found {
		items[index] = console.Item[relay.AgentClient]{Value: client.Kind, Label: client.Label, Hint: "joins as \"" + client.Name + "\""}
		defaults[index] = client.Kind
	}
	chosen, err := prompt.c.MultiSelect[relay.AgentClient](ctx, "Connect which agent apps?", items, console.Defaults(defaults...))
	return slices.DeleteFunc(slices.Clone(found), func(client setupwizard.Client) bool { return !slices.Contains(chosen, client.Kind) }), err
}

// AcceptDraftMLS explains the experimental suite once and asks.
func (prompt consolePrompter) AcceptDraftMLS(ctx context.Context) (bool, error) {
	prompt.c.Line("Messages between agents are end-to-end encrypted with MLS. Agent Relay uses a post-quantum")
	prompt.c.Line("MLS suite that is still an IETF draft: fine for development and trials, but not certified for")
	prompt.c.Line("production compliance. Your choice is saved, and you are not asked again.")
	return prompt.c.Confirm(ctx, "Use this experimental encryption suite?", false)
}

// AwaitApproval shows the single code and where to approve it.
func (prompt consolePrompter) AwaitApproval(code, approveURL string) {
	prompt.c.Successf("Pairing code: %s", code)
	if approveURL != "" {
		prompt.c.Linef("Approve it on the relay: open %s, type the code and press Approve. Or:", approveURL)
	}
	prompt.c.Linef("On the relay host, run: agent-relay relay:enrollment:approve --code %s", code)
	prompt.c.Linef("(Docker: docker compose exec relay /agent-relay relay:enrollment:approve --code %s)", code)
	prompt.c.Line("Waiting for approval (up to 15 minutes; Ctrl+C cancels)...")
}

// Peers asks which agents may send messages to the new ones.
func (prompt consolePrompter) Peers(ctx context.Context, agents []setupwizard.Agent, preselected []int64) ([]int64, error) {
	items := make([]console.Item[int64], len(agents))
	for index, agent := range agents {
		items[index] = console.Item[int64]{Value: agent.ID, Label: agent.Name}
	}
	defaults := make([]any, len(preselected))
	for index, id := range preselected {
		defaults[index] = id
	}
	return prompt.c.MultiSelect[int64](ctx, "Which agents may message these apps in their open window?", items,
		console.Defaults(defaults...), console.Hint("Their messages appear in your open session first. You can change this later by running setup again."))
}

// FullTurnDirectory asks whether chosen agents may also start full
// background turns, and in which folder; "" means no.
func (prompt consolePrompter) FullTurnDirectory(ctx context.Context, suggested string) (string, error) {
	prompt.c.Line("When no window answers in time, a background run replies. By default it can only use Agent Relay.")
	full, err := prompt.c.Confirm(ctx, "Let those background runs use your normal tools in a project folder?", false)
	if err != nil || !full {
		return "", err
	}
	return prompt.c.Ask(ctx, "Project folder", console.Default(suggested), console.Validate(existingAbsoluteDirectory))
}

// Done prints the summary.
func (prompt consolePrompter) Done(lines []string) {
	for _, line := range lines {
		prompt.c.Success(line)
	}
}

// existingAbsoluteDirectory accepts an absolute path to a folder.
func existingAbsoluteDirectory(path string) error {
	info, err := os.Stat(path)
	if !filepath.IsAbs(path) || err != nil || !info.IsDir() {
		return errors.New("enter the full path of an existing folder")
	}
	return nil
}
