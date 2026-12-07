// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !unix

package mcpproxy

import "os/exec"

// applyProviderGroupAttributes keeps the default cancellation on platforms
// without POSIX process groups: the direct provider process is killed and
// [providerTerminationGrace] bounds the wait for its output pipes. Processes
// the provider started itself are not tracked there; Windows job objects
// would be needed for that and are not used yet.
func applyProviderGroupAttributes(*exec.Cmd) {}

// stopProviderGroupMembers has no group to clean up on these platforms.
func stopProviderGroupMembers(*exec.Cmd) {}
