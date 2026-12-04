package enrollclient

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func MLSDatabasePath(installationID string) (string, error) {
	if installationID == "" || len(installationID) > 64 || strings.IndexFunc(installationID, func(char rune) bool {
		return !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || strings.ContainsRune("._-", char))
	}) >= 0 {
		return "", fmt.Errorf("invalid installation ID")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home: %w", err)
	}

	var dataDirectory string
	switch runtime.GOOS {
	case "windows":
		base := os.Getenv("APPDATA")
		if base == "" {
			return "", fmt.Errorf("APPDATA is not set")
		}
		dataDirectory = filepath.Join(base, "AgentRelay", "mls")
	case "darwin":
		dataDirectory = filepath.Join(home, "Library", "Application Support", "AgentRelay", "mls")
	default:
		base := os.Getenv("XDG_DATA_HOME")
		if base == "" {
			base = filepath.Join(home, ".local", "share")
		}
		dataDirectory = filepath.Join(base, "agent-relay", "mls")
	}

	return filepath.Join(dataDirectory, installationID+".sqlite3"), nil
}
