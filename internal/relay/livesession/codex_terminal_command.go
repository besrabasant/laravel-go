// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"path/filepath"
	"slices"
	"strings"
)

// codexWindowSubcommands are the only subcommands that open the terminal
// UI on an existing thread. Every other positional argument, a prompt
// included, is treated as headless, so an unknown future subcommand never
// counts as a window.
var codexWindowSubcommands = []string{"resume", "fork"}

// codexValueFlags take their value as the next argument.
var codexValueFlags = []string{"-c", "--config", "-m", "--model", "-p", "--profile", "-s", "--sandbox",
	"-a", "--ask-for-approval", "-C", "--cd", "-i", "--image", "--add-dir", "--local-provider", "--enable", "--disable"}

// isCodexTerminalClient reports whether a command line runs the Codex
// terminal UI: the native codex binary or a Node launcher of it, with no
// positional argument, or with resume or fork as the first one.
//
// Example: ["codex", "-m", "o3", "resume"] is one; ["codex", "review"] and
// ["codex", "exec-server"] are not.
func isCodexTerminalClient(arguments []string) bool {
	if len(arguments) > 1 && filepath.Base(arguments[0]) == "node" {
		arguments = arguments[1:]
	}
	if len(arguments) == 0 || filepath.Base(arguments[0]) != "codex" {
		return false
	}
	command, found := firstPositional(arguments[1:])
	return !found || slices.Contains(codexWindowSubcommands, command)
}

// firstPositional returns the first argument that is not a flag or a
// flag's value; "--" ends the flags.
func firstPositional(arguments []string) (string, bool) {
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		switch {
		case argument == "--":
			return "--", true
		case !strings.HasPrefix(argument, "-"):
			return argument, true
		case slices.Contains(codexValueFlags, argument):
			index++
		}
	}
	return "", false
}
