// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !linux

package bridgeupgrade

// ProcessImage cannot replace a bridge's image off Linux.
type ProcessImage struct {
	Path string
	Args []string
}

// Replace always fails off Linux.
func (ProcessImage) Replace([]string) error {
	return errInPlaceUnsupported
}
