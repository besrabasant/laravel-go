// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix && !linux

package mcpproxy

import "syscall"

// setProviderParentDeathSignal is a no-op where the kernel offers no
// parent-death signal through [syscall.SysProcAttr]; a provider then stops
// only through cancellation, its time limit, or its own exit.
func setProviderParentDeathSignal(*syscall.SysProcAttr) {}
