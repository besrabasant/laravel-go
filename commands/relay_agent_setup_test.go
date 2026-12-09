// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"go.laravel.com/console"
)

// TestSetupRefusesWithoutAPersonAtATerminal stops before asking anything
// when input is not a terminal, as when an agent runs the command.
func TestSetupRefusesWithoutAPersonAtATerminal(t *testing.T) {
	var output bytes.Buffer
	err := (&AgentRelaySetup{}).Run(t.Context(), console.New(strings.NewReader("y\n"), &output, &output))
	if !errors.Is(err, errSetupNeedsPerson) || output.Len() != 0 {
		t.Fatalf("err %v, output %q", err, output.String())
	}
}
