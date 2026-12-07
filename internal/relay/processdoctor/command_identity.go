// SPDX-License-Identifier: MIT
// Version: 1.0.0

package processdoctor

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"

	"app/internal/relay"
)

// ProcessKind names a program the doctor watches. The values are report
// labels.
type ProcessKind string

const (
	// KindAntigravity is the Antigravity CLI.
	KindAntigravity ProcessKind = "agy"
	// KindClaude is the Claude Code CLI.
	KindClaude ProcessKind = "claude"
	// KindCodex is the Codex CLI or its app-server.
	KindCodex ProcessKind = "codex"
	// KindRelayBridge is an Agent Relay MCP bridge (relay:agent:proxy).
	KindRelayBridge ProcessKind = "agent-relay relay:agent:proxy"
)

// InstallationHash is the first 12 hex digits of the SHA-256 of an Agent
// Relay installation ID, the same prefix as the installation's runtime
// workspace directory. It identifies an installation without revealing the
// credential-store account name.
type InstallationHash string

// HashInstallationID derives the printable installation identifier.
func HashInstallationID(installationID string) InstallationHash {
	sum := sha256.Sum256([]byte(installationID))
	return InstallationHash(hex.EncodeToString(sum[:])[:12])
}

// CommandIdentity is everything the doctor keeps from a command line.
type CommandIdentity struct {
	Kind         ProcessKind
	Client       relay.AgentClient // Relay bridges only; empty if unknown.
	Installation InstallationHash  // Relay bridges only; empty if unknown.
}

// Label is the report's program column: the program, plus a bridge's
// client and hashed installation ID.
//
// Example: "agent-relay relay:agent:proxy --client codex --installation-id sha256:1a2b3c4d5e6f"
func (identity CommandIdentity) Label() string {
	parts := []string{string(identity.Kind)}
	if identity.Client != "" {
		parts = append(parts, "--client "+string(identity.Client))
	}
	if identity.Installation != "" {
		parts = append(parts, "--installation-id sha256:"+string(identity.Installation))
	}
	return strings.Join(parts, " ")
}

// interpreters run a provider CLI as a script named by the next argument.
var interpreters = map[string]bool{"node": true, "bun": true, "deno": true}

// IdentifyCommand classifies a command line and reports false for programs
// the doctor does not watch. The arguments are read only to find the
// program and a bridge's --client and --installation-id; nothing else is
// kept.
func IdentifyCommand(argv []string) (CommandIdentity, bool) {
	program := programName(argv)
	switch ProcessKind(program) {
	case KindAntigravity, KindClaude, KindCodex:
		return CommandIdentity{Kind: ProcessKind(program)}, true
	}
	if program == "agent-relay" && len(argv) > 1 && argv[1] == "relay:agent:proxy" {
		return relayBridgeIdentity(argv[2:]), true
	}
	return CommandIdentity{}, false
}

// programName returns the executable's base name without a platform or
// script suffix, looking past a JavaScript runtime to the script it runs.
func programName(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	name := baseProgramName(argv[0])
	if interpreters[name] && len(argv) > 1 {
		return baseProgramName(argv[1])
	}
	return name
}

// baseProgramName strips directories and .exe, .js, or .mjs.
func baseProgramName(path string) string {
	name := filepath.Base(path)
	for _, suffix := range []string{".exe", ".mjs", ".js"} {
		name = strings.TrimSuffix(name, suffix)
	}
	return name
}

// relayBridgeIdentity keeps a bridge's client and hashed installation ID.
func relayBridgeIdentity(arguments []string) CommandIdentity {
	identity := CommandIdentity{Kind: KindRelayBridge}
	if client, err := relay.ParseAgentClient(flagValue(arguments, "--client")); err == nil {
		identity.Client = client
	}
	if installation := flagValue(arguments, "--installation-id"); installation != "" {
		identity.Installation = HashInstallationID(installation)
	}
	return identity
}

// flagValue finds "--name value" or "--name=value".
func flagValue(arguments []string, name string) string {
	for index, argument := range arguments {
		if value, found := strings.CutPrefix(argument, name+"="); found {
			return value
		}
		if argument == name && index+1 < len(arguments) {
			return arguments[index+1]
		}
	}
	return ""
}
