// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !unix

package providersession

// fileLockHeld cannot see POSIX flocks on this platform and reports the
// file as not held, so delivery proceeds as before.
func fileLockHeld(string) (bool, error) {
	return false, nil
}
