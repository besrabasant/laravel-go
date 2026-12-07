// SPDX-License-Identifier: MIT
// Version: 1.0.0

package hostinstall

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"app/internal/relay/helperinstall"
)

// helperVersionDirectory separates helpers by MLS suite generation.
const helperVersionDirectory = "crypto-pq-draft-v1"

// HelperLayoutForHost returns the helper locations for this host:
// ~/.local/lib/agent-relay/crypto-pq-draft-v1 on Unix and
// %LOCALAPPDATA%\Programs\AgentRelay\crypto-pq-draft-v1 on Windows.
func HelperLayoutForHost() (helperinstall.HelperLayout, error) {
	executable, err := os.Executable()
	if err != nil {
		return helperinstall.HelperLayout{}, fmt.Errorf("locate current executable: %w", err)
	}
	directory, err := helperDirectory()
	if err != nil {
		return helperinstall.HelperLayout{}, err
	}
	name := executableName(helperinstall.HelperPackageName)
	destination := filepath.Join(directory, name)
	return helperinstall.HelperLayout{
		BinaryName: name, Destination: destination, VersionMarker: destination + ".version",
		Companion: filepath.Join(filepath.Dir(executable), name), Executable: executable,
	}, nil
}

// BridgeLayoutForHost returns the bridge locations for this host:
// ~/.local/bin/agent-relay on Unix and
// %LOCALAPPDATA%\Programs\AgentRelay\agent-relay.exe on Windows.
func BridgeLayoutForHost() (helperinstall.BridgeLayout, error) {
	executable, err := os.Executable()
	if err != nil {
		return helperinstall.BridgeLayout{}, fmt.Errorf("locate current executable: %w", err)
	}
	directory, err := bridgeDirectory()
	if err != nil {
		return helperinstall.BridgeLayout{}, err
	}
	return helperinstall.BridgeLayout{
		Destination: filepath.Join(directory, executableName("agent-relay")), Executable: executable,
		TemporaryDirectory: os.TempDir(), HelperName: executableName(helperinstall.HelperPackageName),
	}, nil
}

// helperDirectory returns the helper's install directory.
func helperDirectory() (string, error) {
	if runtime.GOOS == "windows" {
		base, err := windowsProgramsDirectory()
		return filepath.Join(base, helperVersionDirectory), err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home: %w", err)
	}
	return filepath.Join(home, ".local", "lib", "agent-relay", helperVersionDirectory), nil
}

// bridgeDirectory returns the bridge's install directory.
func bridgeDirectory() (string, error) {
	if runtime.GOOS == "windows" {
		return windowsProgramsDirectory()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home: %w", err)
	}
	return filepath.Join(home, ".local", "bin"), nil
}

// windowsProgramsDirectory returns %LOCALAPPDATA%\Programs\AgentRelay.
func windowsProgramsDirectory() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return "", errors.New("LOCALAPPDATA is not set")
	}
	return filepath.Join(base, "Programs", "AgentRelay"), nil
}

// executableName adds ".exe" on Windows.
func executableName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
