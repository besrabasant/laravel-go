// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !linux

package bridgescan

// ProcScanner finds nothing outside Linux, where /proc is not available.
type ProcScanner struct{ Root string }

// Bridges returns no bridges.
func (ProcScanner) Bridges(string) ([]Bridge, error) { return nil, nil }

// LockHolder returns no holder.
func (ProcScanner) LockHolder(string) (int, error) { return 0, nil }
