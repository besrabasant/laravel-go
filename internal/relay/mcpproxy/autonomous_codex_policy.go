// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"strconv"
	"strings"
)

// codexFeature names a Codex CLI feature flag the reply turn switches off.
// The values are Codex's own `--disable` names. Unknown names make Codex exit
// before any model call, so a renamed flag fails closed instead of silently
// leaving a tool enabled.
type codexFeature string

// Codex features that would give a reply turn access beyond the relay tools.
const (
	codexFeatureShell           codexFeature = "shell_tool"                   // Shell command tool.
	codexFeatureUnifiedExec     codexFeature = "unified_exec"                 // PTY command sessions.
	codexFeatureViewImage       codexFeature = "view_image"                   // Reads local image files.
	codexFeatureApps            codexFeature = "apps"                         // ChatGPT apps and connectors.
	codexFeaturePlugins         codexFeature = "plugins"                      // Plugin-provided tools.
	codexFeatureMemories        codexFeature = "memories"                     // Cross-session memory storage.
	codexFeatureGoals           codexFeature = "goals"                        // Persisted goal state.
	codexFeatureBrowser         codexFeature = "browser_use"                  // Browser automation.
	codexFeatureExternalBrowser codexFeature = "browser_use_external"         // External browser automation.
	codexFeatureInAppBrowser    codexFeature = "in_app_browser"               // Embedded browser.
	codexFeatureComputerUse     codexFeature = "computer_use"                 // Desktop control.
	codexFeatureImageGeneration codexFeature = "image_generation"             // Hosted image generation.
	codexFeatureMultiAgent      codexFeature = "multi_agent"                  // Sub-agent spawning.
	codexFeatureMultiAgentV2    codexFeature = "multi_agent_v2"               // Sub-agent spawning, v2.
	codexFeatureToolSuggest     codexFeature = "tool_suggest"                 // Tool discovery and install hints.
	codexFeatureMCPInstall      codexFeature = "skill_mcp_dependency_install" // Installs MCP servers for skills.
	codexFeatureHooks           codexFeature = "hooks"                        // Lifecycle hook commands.
)

// codexDisabledFeatures lists every feature switched off for reply turns.
var codexDisabledFeatures = []codexFeature{
	codexFeatureShell, codexFeatureUnifiedExec, codexFeatureViewImage, codexFeatureApps,
	codexFeaturePlugins, codexFeatureMemories, codexFeatureGoals, codexFeatureBrowser,
	codexFeatureExternalBrowser, codexFeatureInAppBrowser, codexFeatureComputerUse,
	codexFeatureImageGeneration, codexFeatureMultiAgent, codexFeatureMultiAgentV2,
	codexFeatureToolSuggest, codexFeatureMCPInstall, codexFeatureHooks,
}

// codexLockdownConfig pins the sandbox and approval policy for reply turns.
// The read-only sandbox rejects apply_patch writes; approval policy "never"
// means anything that would need approval is refused rather than reviewed;
// web search is off; and the global prompt history is not written. The
// options precede `resume`, so they also apply to resumed threads.
var codexLockdownConfig = []string{
	`sandbox_mode="read-only"`,
	`approval_policy="never"`,
	`web_search="disabled"`,
	`history.persistence="none"`,
}

// appendCodexLockdown restricts a reply turn to the relay MCP tools.
// `--strict-config` makes Codex reject any key or value it does not
// recognise, and `--ignore-rules` stops user exec-policy rules from allowing
// commands. Example output fragment:
//
//	--strict-config --ignore-rules -c sandbox_mode="read-only" ... --disable shell_tool ...
func appendCodexLockdown(arguments []string) []string {
	arguments = append(arguments, "--strict-config", "--ignore-rules")
	for _, setting := range codexLockdownConfig {
		arguments = append(arguments, "-c", setting)
	}
	for _, feature := range codexDisabledFeatures {
		arguments = append(arguments, "--disable", string(feature))
	}
	return arguments
}

// appendCodexRelayToolPolicy exposes only the five relay messaging tools of
// the agent-relay server and approves their calls without a prompt, which
// replaces Codex's automatic approval review.
func appendCodexRelayToolPolicy(arguments []string) []string {
	arguments = append(arguments, "-c", codexEnabledRelayTools())
	return append(arguments, "-c", `mcp_servers.agent-relay.default_tools_approval_mode="approve"`)
}

// codexEnabledRelayTools serialises the relay tool allow-list as a TOML array.
func codexEnabledRelayTools() string {
	values := make([]string, len(autonomousRelayTools))
	for index, tool := range autonomousRelayTools {
		values[index] = strconv.Quote(tool)
	}
	return "mcp_servers.agent-relay.enabled_tools=[" + strings.Join(values, ",") + "]"
}
