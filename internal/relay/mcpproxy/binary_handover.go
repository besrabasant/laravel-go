// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"log/slog"
	"os"
	"runtime"
	"time"
)

// binaryHandoverInterval is how often the watcher checks whether the
// installed agent-relay binary was replaced.
const binaryHandoverInterval = 30 * time.Second

// binaryReplacement reports whether the agent-relay binary on disk is no
// longer the one this process runs, so a bridge started from the new binary
// should own the watcher. Adapter: [procBinaryReplacement].
type binaryReplacement interface {
	Replaced() bool
}

// procBinaryReplacement compares the running image (/proc/self/exe, which
// stays readable after the file is replaced) with the file now at the
// executable's path. It is Linux-only and reports false elsewhere or when
// either file cannot be read, so an unreadable check never stops a watcher.
type procBinaryReplacement struct{}

// Replaced reports whether the installed file is a different file.
func (procBinaryReplacement) Replaced() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	running, err := os.Stat("/proc/self/exe")
	if err != nil {
		return false
	}
	path, err := os.Executable()
	if err != nil {
		return false
	}
	installed, err := os.Stat(path)
	return err == nil && !os.SameFile(running, installed)
}

// stopOnBinaryReplacement cancels the watcher once the binary was replaced,
// which releases the watcher lock for a bridge started from the new binary.
func stopOnBinaryReplacement(ctx context.Context, stop context.CancelFunc, binary binaryReplacement, interval time.Duration) {
	for waitFor(ctx, interval) {
		if binary.Replaced() {
			slog.Info("agent-relay binary was replaced; handing the relay watcher to a newer bridge")
			stop()
			return
		}
	}
}

// cancelWhenDone forwards the worker's result and then cancels its context,
// so the replacement check ends with the worker.
func cancelWhenDone(done <-chan error, cancel context.CancelFunc) <-chan error {
	forwarded := make(chan error, 1)
	go func() {
		err := <-done
		cancel()
		forwarded <- err
	}()
	return forwarded
}
