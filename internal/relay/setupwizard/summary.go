// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupwizard

import (
	"strings"

	"app/internal/relay"
)

// reloadAdvice tells the person how each app picks up its new settings.
var reloadAdvice = map[relay.AgentClient]string{
	relay.ClientClaude:      "in Claude Code, run /mcp and reconnect agent-relay (or restart Claude Code)",
	relay.ClientCodex:       "restart Codex",
	relay.ClientAntigravity: "restart Antigravity",
}

// Summary is what setup tells the person at the end: what was set up and
// which apps passed their checks, the problems the checks found (each with
// its fix), and which apps to restart or reconnect.
type Summary struct {
	Done     []string
	Problems []string
	Next     string
}

// summary builds the end-of-setup summary.
func summary(apps configuredApps, answers choices, checked []checkedApp) Summary {
	done := append(connectionLines(apps), deliveryLines(answers)...)
	passed, problems := healthLines(checked)
	problems = append(skippedLines(apps.skipped), problems...)
	return Summary{Done: append(done, passed...), Problems: problems, Next: reloadLine(apps.all())}
}

// connectionLines say how each app is connected.
func connectionLines(apps configuredApps) []string {
	lines := make([]string, 0, len(apps.kept)+len(apps.enrolled))
	for _, one := range apps.kept {
		lines = append(lines, one.Client.Label+" is already connected as \""+one.Client.Name+"\"; settings updated.")
	}
	for _, one := range apps.enrolled {
		lines = append(lines, one.Client.Label+" is connected as \""+one.Client.Name+"\".")
	}
	return lines
}

// deliveryLines describe the optional delivery choices that were made.
func deliveryLines(answers choices) []string {
	var lines []string
	if answers.directory != "" {
		lines = append(lines, "Chosen agents may also answer with your normal tools in "+answers.directory+".")
	}
	if len(answers.workPeers) > 0 {
		lines = append(lines, "Agents you trust to assign work ask the open window to carry their requests out, within your rules and approvals.")
	}
	return lines
}

// healthLines give one line per app, among the passed ones when every
// check passed and otherwise among the problems, with each fix.
func healthLines(checked []checkedApp) (passed, problems []string) {
	for _, one := range checked {
		if one.health.OK() {
			passed = append(passed, one.app.Client.Label+": all checks passed.")
			continue
		}
		problems = append(problems, one.app.Client.Label+": "+strings.Join(one.health.Problems, " "))
	}
	return passed, problems
}

// skippedLines say which apps were left untouched and what to do.
func skippedLines(skipped []Unchecked) []string {
	lines := make([]string, 0, len(skipped))
	for _, one := range skipped {
		lines = append(lines, one.Client.Label+" is set up for this relay but could not be checked: "+one.Reason+
			". Run agent-relay doctor, then setup again; nothing was changed for it.")
	}
	return lines
}

// reloadLine names every configured app and how it loads its settings;
// "" when no app was configured.
func reloadLine(all []Installed) string {
	if len(all) == 0 {
		return ""
	}
	steps := make([]string, 0, len(all))
	for _, one := range all {
		steps = append(steps, reloadAdvice[one.Client.Kind])
	}
	return "To start using Agent Relay: " + strings.Join(steps, "; ") + "."
}
