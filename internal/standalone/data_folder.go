// SPDX-License-Identifier: MIT
// Version: 1.0.0

package standalone

import (
	"os"
	"path/filepath"
	"runtime"
)

// DataFolder is AGENT_RELAY_HOME, else the user's data folder:
// ~/.local/share/agent-relay on Linux, the user configuration folder's
// agent-relay elsewhere.
func DataFolder() (string, error) {
	if folder, ok := os.LookupEnv("AGENT_RELAY_HOME"); ok && folder != "" {
		return filepath.Abs(folder)
	}
	if runtime.GOOS == "linux" {
		return linuxDataFolder()
	}
	base, err := os.UserConfigDir()
	return filepath.Join(base, "agent-relay"), err
}

// linuxDataFolder follows XDG_DATA_HOME.
func linuxDataFolder() (string, error) {
	if base, ok := os.LookupEnv("XDG_DATA_HOME"); ok && filepath.IsAbs(base) {
		return filepath.Join(base, "agent-relay"), nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "agent-relay"), err
}
