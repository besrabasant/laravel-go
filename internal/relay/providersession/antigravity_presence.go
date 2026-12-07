// SPDX-License-Identifier: MIT
// Version: 1.0.0

package providersession

import (
	"os"
	"path/filepath"
)

// AntigravityPresenceProbe checks the presence lock the Antigravity CLI holds
// for each open conversation. agy refuses a second open with "Conversation
// already open ... in another CLI instance", so the relay checks first.
type AntigravityPresenceProbe struct {
	directory string // Presence lock directory.
}

// NewAntigravityPresenceProbe checks presence locks in directory.
func NewAntigravityPresenceProbe(directory string) AntigravityPresenceProbe {
	return AntigravityPresenceProbe{directory: directory}
}

// AntigravityPresenceDirectory returns ~/.gemini/antigravity-cli/presence.
func AntigravityPresenceDirectory() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".gemini", "antigravity-cli", "presence"), nil
}

// SessionOpen reports whether another process holds the conversation's
// presence lock. The probe takes and immediately releases a non-blocking
// lock on the existing file; it never creates or deletes the file.
func (probe AntigravityPresenceProbe) SessionOpen(id SessionID) (bool, error) {
	return fileLockHeld(filepath.Join(probe.directory, string(id)+".lock"))
}

// antigravityProbeForUser builds the probe for the current user's home.
func antigravityProbeForUser() OpenSessionProbe {
	directory, err := AntigravityPresenceDirectory()
	if err != nil {
		return nil
	}
	return NewAntigravityPresenceProbe(directory)
}
