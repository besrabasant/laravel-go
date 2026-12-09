// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
)

// ResumeEnvironment names the inherited descriptor holding the session an
// earlier image of this process saved. It is set only for an image started
// by [InPlaceUpgrade].
const ResumeEnvironment = "AGENT_RELAY_RESUME_FD"

// maxResumeStateSize bounds the saved state: the handshake plus at most one
// unread line of [maxLineLength] and what preceded it.
const maxResumeStateSize = 4 * maxLineLength

// errResumeStateNotAFile refuses a descriptor that is not a regular file,
// such as a standard stream named by mistake.
var errResumeStateNotAFile = errors.New("the saved MCP session is not a regular file")

// TakeResumeState reads, closes and forgets the session an earlier image
// saved: it removes [ResumeEnvironment] so no later process inherits it.
// It returns nil when this image was started normally, and an error when a
// saved session exists but cannot be read; such a bridge must not wait for
// an initialize the agent will never send again.
func TakeResumeState() (*ResumeState, error) {
	value, ok := os.LookupEnv(ResumeEnvironment)
	if !ok {
		return nil, nil
	}
	_ = os.Unsetenv(ResumeEnvironment)
	fd, err := strconv.Atoi(value)
	if err != nil || fd <= 2 {
		return nil, fmt.Errorf("%s=%q does not name a saved MCP session", ResumeEnvironment, value)
	}
	state, err := readResumeState(os.NewFile(uintptr(fd), "agent-relay-resume"))
	if err != nil {
		return nil, err
	}
	return &state, nil
}

// readResumeState reads and closes file.
func readResumeState(file *os.File) (ResumeState, error) {
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return ResumeState{}, errors.Join(errResumeStateNotAFile, err)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxResumeStateSize+1))
	if err != nil {
		return ResumeState{}, fmt.Errorf("read the saved MCP session: %w", err)
	}
	if len(data) > maxResumeStateSize {
		return ResumeState{}, errors.New("the saved MCP session is too large")
	}
	return decodeResumeState(data)
}
