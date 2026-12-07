// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"app/internal/relay/replydelivery"
)

// providerProcess is one provider CLI invocation for a reply turn. The
// arguments carry relay identifiers and validated session IDs only, never
// message text.
type providerProcess struct {
	executable string   // Provider CLI name, resolved through PATH.
	arguments  []string // Complete argument list, prompt included.
	directory  string   // Working directory the provider runs in.
}

// providerOutputObserver receives each stdout line of a provider turn. It
// may extract identifiers but must never retain or log the line, which can
// hold decrypted message content.
type providerOutputObserver func(line string) error

// runProviderProcess runs one provider turn, fresh or forked, under the
// turn time limit, streams stdout through observe, and discards stderr.
// Hitting the turn's own time limit wraps [replydelivery.ErrTurnTimedOut];
// cancellation by the bridge does not. Either way the turn's whole process
// group is stopped, as is anything left in it after the provider exits (see
// [providerProcessGroup]).
func runProviderProcess(ctx context.Context, process providerProcess, observe providerOutputObserver) error {
	runtimeContext, cancel := context.WithTimeout(ctx, autonomousRuntimeTimeout)
	defer cancel()
	command := exec.CommandContext(runtimeContext, process.executable, process.arguments...)
	group := newProviderProcessGroup(command)
	defer group.Close()
	command.Dir, command.Env = process.directory, autonomousChildProcessEnvironment()
	command.Stderr = io.Discard
	return autonomousTurnLimitError(ctx, runtimeContext, startAndObserveProvider(command, observe))
}

// autonomousTurnLimitError marks a failure caused by the turn's own time
// limit rather than by the parent bridge shutting down.
func autonomousTurnLimitError(parent, runtimeContext context.Context, err error) error {
	if err == nil || parent.Err() != nil || !errors.Is(runtimeContext.Err(), context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("%w after %s: %w", replydelivery.ErrTurnTimedOut, autonomousRuntimeTimeout, err)
}

// startAndObserveProvider starts the process and drains its output before
// waiting, so the provider never blocks on a full pipe.
func startAndObserveProvider(command *exec.Cmd, observe providerOutputObserver) error {
	stdout, err := command.StdoutPipe()
	if err != nil {
		return fmt.Errorf("capture provider turn output: %w", err)
	}
	if err = command.Start(); err != nil {
		return fmt.Errorf("start provider turn: %w", err)
	}
	readErr := observeProviderOutput(stdout, observe)
	return errors.Join(readErr, command.Wait())
}

// observeProviderOutput passes lines to observe until it fails, keeps
// draining the output afterwards, and reports the observer's error.
func observeProviderOutput(output io.Reader, observe providerOutputObserver) error {
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 4096), 32*1024*1024)
	var observeErr error
	for scanner.Scan() {
		if observeErr == nil {
			observeErr = observe(scanner.Text())
		}
	}
	return errors.Join(observeErr, scanner.Err())
}

// normalizeProviderOutput removes an optional JSON line prefix before decoding provider events.
func normalizeProviderOutput(line string) string {
	return strings.TrimSpace(strings.TrimPrefix(line, "data: "))
}
