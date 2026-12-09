// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !linux

package bridgeupgrade

// InheritedResumeStore cannot hand state across exec off Linux; the bridge
// moves to a new binary through the child handover there.
type InheritedResumeStore struct{}

// Save always fails off Linux.
func (InheritedResumeStore) Save(ResumeState) (ResumeHandoff, error) {
	return ResumeHandoff{}, errInPlaceUnsupported
}
