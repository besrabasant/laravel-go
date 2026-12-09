// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"go.laravel.com/console"

	"app/internal/relay"
	"app/internal/relay/agenthook"
	"app/internal/relay/enrollclient"
	"app/internal/relay/livesession"
	"app/internal/relay/mcpproxy"
)

// maxHookInput bounds the hook payload read from standard input.
const maxHookInput = 64 << 10

// RelayAgentHook answers an Antigravity CLI hook (hooks.json) with what the
// session should know about Agent Relay: SessionStart gives the watcher
// instructions, PreInvocation names newly offered messages, and Stop keeps
// the session going once for an unannounced message or a stopped watcher.
// It never prints message text and always exits 0 with valid JSON, so a
// failure never blocks the agent.
//
// Example (in ~/.gemini/config/hooks.json):
//
//	agent-relay relay:agent:hook --client=antigravity --event=PreInvocation
type RelayAgentHook struct {
	client string
	event  string
}

// Name returns the command name.
func (*RelayAgentHook) Name() string { return "relay:agent:hook" }

// Description explains the command.
func (*RelayAgentHook) Description() string {
	return "Answer an Antigravity CLI hook (SessionStart, PreInvocation, Stop) about relay messages offered to the session"
}

// Flags declares the client and the hook event.
func (command *RelayAgentHook) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.client, "client", "antigravity", "Enrolled client whose installation the hook serves")
	flags.StringVar(&command.event, "event", "", "Hook event: SessionStart, PreInvocation or Stop")
}

// Run prints the hook's JSON answer; errors are logged and answered with {}.
func (command *RelayAgentHook) Run(_ context.Context, c *console.Console) error {
	answer, err := command.answer(os.Stdin)
	if err != nil {
		slog.Warn("agent-relay hook", "event", command.event, "error", err)
		answer = map[string]any{}
	}
	return json.NewEncoder(c.Stdout()).Encode(answer)
}

// answer builds the JSON for the event.
func (command *RelayAgentHook) answer(input io.Reader) (map[string]any, error) {
	if format, ok := hookFormats[command.client]; ok {
		return format(command.event)
	}
	return command.defaultAnswer(input)
}

// defaultAnswer answers in the Antigravity-style format.
func (command *RelayAgentHook) defaultAnswer(input io.Reader) (map[string]any, error) {
	hook, err := command.hook()
	if err != nil {
		return nil, err
	}
	switch command.event {
	case "SessionStart":
		return injectSystemMessage(hook.SessionStart(), nil)
	case "PreInvocation":
		return injectSystemMessage(hook.PreInvocation())
	case "Stop":
		return continueWith(hook.Stop(continuationActive(input)))
	}
	return nil, errors.New("--event must be SessionStart, PreInvocation or Stop")
}

// hook wires the core to the installation's files.
func (command *RelayAgentHook) hook() (agenthook.Hook, error) {
	installationID, err := hookInstallation(command.client)
	if err != nil {
		return agenthook.Hook{}, err
	}
	offersPath, err := mcpproxy.LiveOffersPath(installationID)
	if err != nil {
		return agenthook.Hook{}, err
	}
	lockPath, err := mcpproxy.LiveWatchLockPath(installationID)
	announced := agenthook.AnnouncedFile{Path: filepath.Join(filepath.Dir(offersPath), installationID+".hook-announced.json")}
	return agenthook.NewHook(agenthook.OfferFile{Path: offersPath}, announced, livesession.NewFileLockPresence(lockPath),
		agenthook.SystemClock{}, watchCommandFor(command.client)), err
}

// hookInstallation finds the installation enrolled for client.
func hookInstallation(client string) (string, error) {
	parsed, err := relay.ParseAgentClient(client)
	if err != nil {
		return "", err
	}
	return enrollclient.InstallationIDForClient(parsed)
}

// watchCommandFor is the exact background command the agent runs.
func watchCommandFor(client string) string {
	executable, err := os.Executable()
	if err != nil {
		executable = "agent-relay"
	}
	return executable + " relay:agent:live-session:watch --client=" + client + " --once"
}

// continuationActive reads the Stop payload's continuationActive flag; an
// unreadable payload counts as already continued, so it never loops.
func continuationActive(input io.Reader) bool {
	var payload struct {
		ContinuationActive *bool `json:"continuationActive"`
	}
	if json.NewDecoder(io.LimitReader(input, maxHookInput)).Decode(&payload) != nil || payload.ContinuationActive == nil {
		return true
	}
	return *payload.ContinuationActive
}

// injectSystemMessage answers SessionStart and PreInvocation.
func injectSystemMessage(text string, err error) (map[string]any, error) {
	if err != nil || text == "" {
		return map[string]any{}, err
	}
	step := map[string]any{"systemMessage": map[string]any{"systemMessage": text}}
	return map[string]any{"injectSteps": []any{step}}, nil
}

// continueWith answers Stop.
func continueWith(reason string, err error) (map[string]any, error) {
	if err != nil || reason == "" {
		return map[string]any{}, err
	}
	return map[string]any{"decision": "continue", "reason": reason}, nil
}
