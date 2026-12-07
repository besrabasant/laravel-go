// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !unix

package mcpproxy

import "context"

// keepAwakeOnTerminalStop does nothing where terminals have no stop signal.
func keepAwakeOnTerminalStop(context.Context) {}
