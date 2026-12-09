// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package bridgeupgrade

import (
	"fmt"
	"syscall"
)

// ProcessImage replaces this process with Path, run with Args (Args[0]
// included), through execve(2). The PID, the parent and every descriptor
// not marked close-on-exec stay: the standard streams and the resume
// handoff. Go opens every other descriptor close-on-exec, so sockets,
// locks and files of the old image close with it.
type ProcessImage struct {
	Path string
	Args []string
}

// Replace runs execve(2); it returns only when that failed.
func (image ProcessImage) Replace(environment []string) error {
	if err := syscall.Exec(image.Path, image.Args, environment); err != nil {
		return fmt.Errorf("run %s in place of this bridge: %w", image.Path, err)
	}
	return nil
}
