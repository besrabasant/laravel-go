// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"testing"
)

// TestSecureBridgeLifetimeCancelsOnlyBridgeContext covers clean MCP disconnection without touching parent work.
func TestSecureBridgeLifetimeCancelsOnlyBridgeContext(t *testing.T) {
	parentContext := t.Context()
	var bridgeContext context.Context
	err := runSecureBridgeLifetime(parentContext, captureBridgeContext(&bridgeContext))
	assertBridgeContextClosed(t, err, bridgeContext, parentContext)
}

// captureBridgeContext records the child context created for one MCP bridge lifetime.
func captureBridgeContext(captured *context.Context) func(context.Context) error {
	return func(bridgeContext context.Context) error {
		*captured = bridgeContext
		return nil
	}
}

// assertBridgeContextClosed checks bridge shutdown cancels only resources owned by that bridge.
func assertBridgeContextClosed(t *testing.T, err error, bridgeContext, parentContext context.Context) {
	t.Helper()
	if err != nil || bridgeContext.Err() != context.Canceled {
		t.Fatalf("bridge lifetime = %v, context error = %v", err, bridgeContext.Err())
	}
	if parentContext.Err() != nil {
		t.Fatalf("parent context was canceled: %v", parentContext.Err())
	}
}
