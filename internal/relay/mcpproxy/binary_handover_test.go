// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// flippingBinary reports a replacement once replaced is set.
type flippingBinary struct{ replaced atomic.Bool }

// Replaced returns the current flag.
func (binary *flippingBinary) Replaced() bool { return binary.replaced.Load() }

// TestWatcherStopsWhenBinaryIsReplaced cancels the worker context after the
// binary is replaced, and not before.
func TestWatcherStopsWhenBinaryIsReplaced(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	binary := &flippingBinary{}
	go stopOnBinaryReplacement(ctx, cancel, binary, time.Millisecond)
	time.Sleep(10 * time.Millisecond)
	if ctx.Err() != nil {
		t.Fatal("watcher stopped before the binary was replaced")
	}
	binary.replaced.Store(true)
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("watcher kept running after the binary was replaced")
	}
}
