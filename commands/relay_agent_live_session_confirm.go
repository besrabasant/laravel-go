// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"fmt"
	"os"

	"go.laravel.com/console"
	"golang.org/x/term"
)

// errLiveRegistrationNeedsTerminal refuses a registration that nobody
// confirmed at a terminal.
var errLiveRegistrationNeedsTerminal = errors.New("run relay:agent:live-session:register in an interactive terminal to confirm it, or pass --yes from a script you control")

// errLiveRegistrationDeclined is returned when the user answers no.
var errLiveRegistrationDeclined = errors.New("live session not registered")

// confirm asks the user to approve the peers and channels on an interactive
// terminal. --yes skips the question with a warning; without a terminal the
// registration is refused.
func (command *RelayAgentLiveSessionRegister) confirm(ctx context.Context, c *console.Console) error {
	if command.yes {
		c.Warn("Registering without confirmation (--yes). Never let an agent run this command with --yes.")
		return nil
	}
	if !command.isInteractive(c) {
		return errLiveRegistrationNeedsTerminal
	}
	approved, err := c.Confirm(ctx, command.question(), false)
	if err != nil || !approved {
		return errors.Join(errLiveRegistrationDeclined, err)
	}
	return nil
}

// question names what the user is approving.
func (command *RelayAgentLiveSessionRegister) question() string {
	return fmt.Sprintf("Push the full text of messages from peers %v into this session (channels: %v)?", command.peers, command.channels)
}

// isInteractive uses the injected check or the terminal check.
func (command *RelayAgentLiveSessionRegister) isInteractive(c *console.Console) bool {
	if command.interactive != nil {
		return command.interactive(c)
	}
	return interactiveTerminal(c)
}

// interactiveTerminal reports whether the console reads from a terminal.
func interactiveTerminal(c *console.Console) bool {
	file, ok := c.Input.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}
