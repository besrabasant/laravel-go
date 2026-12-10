// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !linux

package bridgeupgrade

// DetachedSuccessor cannot hand the agent's session to a successor off
// Linux, where the session cannot be saved for it.
type DetachedSuccessor struct {
	Path string
	Args []string
	Exit func(code int)
}

// Replace always fails off Linux.
func (DetachedSuccessor) Replace([]string) error {
	return errInPlaceUnsupported
}
