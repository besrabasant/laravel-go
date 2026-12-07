// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !unix

package livesession

// Resolve always refuses outside Unix, like [OwnerOnlySocket.OwnerOnly].
func (LinkedOwnerOnlySocket) Resolve(string) (string, error) {
	return "", errSocketNotOwnerOnly
}
