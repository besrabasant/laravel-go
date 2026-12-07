// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !unix

package livesession

// OwnerOnly always refuses: without Unix file ownership the socket's owner
// cannot be confirmed, so live pushes over sockets are Unix-only.
func (OwnerOnlySocket) OwnerOnly(string) error {
	return errSocketNotOwnerOnly
}

// ownerOnlyFile always refuses for the same reason.
func ownerOnlyFile(string) error {
	return errFileNotOwnerOnly
}
