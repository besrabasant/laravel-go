// SPDX-License-Identifier: MIT
// Version: 1.0.0

package hostinstall

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// OSWorkingDirectory reports the process's current directory.
type OSWorkingDirectory struct{}

// Getwd returns os.Getwd.
func (OSWorkingDirectory) Getwd() (string, error) { return os.Getwd() }

// ExecRunner runs build programs as child processes.
type ExecRunner struct{}

// Run starts program in directory and waits for it. A failure's error
// includes the combined output so the user can see the compiler message.
func (ExecRunner) Run(ctx context.Context, directory, program string, args ...string) error {
	command := exec.CommandContext(ctx, program, args...)
	command.Dir = directory
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
