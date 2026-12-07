// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "syscall"

// setProviderParentDeathSignal asks Linux to SIGKILL the provider when the
// bridge that started it dies, so a crashed or killed bridge cannot leave a
// turn running with nobody to stop it. SIGKILL is used because agent CLIs
// have been seen ignoring SIGTERM and SIGHUP. Linux delivers the signal when
// the OS thread that started the provider exits; Go keeps its threads alive
// unless a goroutine locked to one exits, which the bridge does not do when
// starting providers. Only the direct provider gets this signal; its own
// children lose their stdio and normally exit with it, and
// relay:agent:doctor reports any that remain.
func setProviderParentDeathSignal(attributes *syscall.SysProcAttr) {
	attributes.Pdeathsig = syscall.SIGKILL
}
