// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"runtime"

	"go.laravel.com/console"

	"app/internal/buildinfo"
	"app/internal/relay/mcpproxy"
	"app/internal/relay/selfupdate"
	"app/internal/relay/selfupdate/hostupdate"
)

// AgentRelayUpdate is `agent-relay update`: it installs the newest release
// (or a pinned one) after checking it against the release's SHA256SUMS.
type AgentRelayUpdate struct {
	check   bool
	version string
}

// Name is the command name.
func (*AgentRelayUpdate) Name() string { return "update" }

// Description is shown in the command list.
func (*AgentRelayUpdate) Description() string {
	return "Install the newest Agent Relay release for this machine"
}

// Flags binds --check and --version.
func (command *AgentRelayUpdate) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&command.check, "check", false, "Only report whether a newer release exists")
	flags.StringVar(&command.version, "version", "", "Install this release (for example 1.2.0) instead of the newest")
}

// Run plans the update, then applies it unless --check.
func (command *AgentRelayUpdate) Run(ctx context.Context, c *console.Console) error {
	updater, plan, err := command.plan(ctx)
	if err != nil {
		return err
	}
	if command.check || plan.UpToDate {
		reportPlan(c, plan)
		return nil
	}
	return applyUpdate(ctx, c, updater, plan)
}

// plan refuses background runs and plans the update.
func (command *AgentRelayUpdate) plan(ctx context.Context) (*selfupdate.Updater, selfupdate.Plan, error) {
	if mcpproxy.InBackgroundRun() {
		return nil, selfupdate.Plan{}, errors.New("agent-relay update replaces the programs your agents run; run it yourself in a terminal")
	}
	updater, pinned, err := command.updater()
	if err != nil {
		return nil, selfupdate.Plan{}, err
	}
	plan, err := updater.Check(ctx, pinned)
	return updater, plan, err
}

// updater wires the core to GitHub and this machine.
func (command *AgentRelayUpdate) updater() (*selfupdate.Updater, *selfupdate.Version, error) {
	pinned, err := command.pinned()
	if err != nil {
		return nil, nil, err
	}
	installer, err := hostupdate.NewFileInstaller()
	download := hostupdate.NewDownloader()
	releases := hostupdate.GitHubReleases{Repository: buildinfo.Repository, Download: download}
	platform := selfupdate.Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}
	return selfupdate.New(releases, download, hostupdate.ArchiveUnpacker{}, installer, platform, buildinfo.Version), pinned, err
}

// pinned is the --version release, or nil for the newest.
func (command *AgentRelayUpdate) pinned() (*selfupdate.Version, error) {
	if command.version == "" {
		return nil, nil
	}
	version, err := selfupdate.ParseVersion(command.version)
	return &version, err
}

// reportPlan says whether an update is available.
func reportPlan(c *console.Console, plan selfupdate.Plan) {
	if plan.UpToDate {
		c.Successf("Agent Relay %s is installed; there is nothing newer to install.", plan.Current)
		return
	}
	c.Infof("Agent Relay %s is available (this is %s). Run agent-relay update to install it.", plan.Target.Version, plan.Current)
}

// applyUpdate installs the plan and says what to restart.
func applyUpdate(ctx context.Context, c *console.Console, updater *selfupdate.Updater, plan selfupdate.Plan) error {
	c.Infof("Installing Agent Relay %s (this is %s)...", plan.Target.Version, plan.Current)
	path, err := updater.Apply(ctx, plan)
	if err != nil {
		return err
	}
	c.Successf("Installed %s at %s.", plan.Target.Version, path)
	c.Line("Restart each agent app (or reconnect its MCP servers) so it starts the new version.")
	c.Line("agent-relay relay:agent:doctor lists agent processes still running the old one.")
	return nil
}
