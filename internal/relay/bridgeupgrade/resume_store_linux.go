// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package bridgeupgrade

import (
	"encoding/json"
	"fmt"
	"strconv"

	"golang.org/x/sys/unix"
)

// InheritedResumeStore saves a [ResumeState] in an anonymous memory file
// (memfd) whose descriptor survives exec, and names that descriptor in
// [ResumeEnvironment]. The state never touches the disk, and only this
// process, and through /proc the same user, can reach it.
type InheritedResumeStore struct{}

// Save writes state to a new memfd left open across exec.
func (InheritedResumeStore) Save(state ResumeState) (ResumeHandoff, error) {
	encoded, err := json.Marshal(state)
	if err != nil {
		return ResumeHandoff{}, fmt.Errorf("encode the MCP session: %w", err)
	}
	fd, err := unix.MemfdCreate("agent-relay-resume", 0)
	if err != nil {
		return ResumeHandoff{}, fmt.Errorf("create the MCP session handoff: %w", err)
	}
	if err := writeAndRewind(fd, encoded); err != nil {
		_ = unix.Close(fd)
		return ResumeHandoff{}, err
	}
	release := func() { _ = unix.Close(fd) }
	return ResumeHandoff{Environment: ResumeEnvironment + "=" + strconv.Itoa(fd), Release: release}, nil
}

// writeAndRewind writes all of data and seeks back to its start.
func writeAndRewind(fd int, data []byte) error {
	for written := 0; written < len(data); {
		n, err := unix.Write(fd, data[written:])
		if err != nil {
			return fmt.Errorf("write the MCP session handoff: %w", err)
		}
		written += n
	}
	if _, err := unix.Seek(fd, 0, 0); err != nil {
		return fmt.Errorf("rewind the MCP session handoff: %w", err)
	}
	return nil
}
