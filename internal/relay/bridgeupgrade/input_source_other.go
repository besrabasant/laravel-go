// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !linux

package bridgeupgrade

import "os"

// blockingInput reads stdin with plain blocking reads. It cannot be
// interrupted, so off Linux a bridge never replaces its image and moves to
// a new binary through the child handover instead.
type blockingInput struct{}

// newStdinSource returns the agent's input: this process's stdin.
func newStdinSource() (InputSource, error) {
	return blockingInput{}, nil
}

// Read reads stdin.
func (blockingInput) Read(buffer []byte) (int, error) {
	return os.Stdin.Read(buffer)
}

// Interrupt always fails: a blocked read of stdin cannot be stopped.
func (blockingInput) Interrupt() error {
	return errInterruptUnsupported
}

// Rearm does nothing.
func (blockingInput) Rearm() {}
