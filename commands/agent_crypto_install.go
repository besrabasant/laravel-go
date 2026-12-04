package commands

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func installAgentCryptoHelper() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home: %w", err)
	}
	name := "agent-relay-crypto"
	directory := filepath.Join(home, ".local", "lib", "agent-relay", "crypto-pq-draft-v1")
	if runtime.GOOS == "windows" {
		name += ".exe"
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			return "", fmt.Errorf("LOCALAPPDATA is not set")
		}
		directory = filepath.Join(base, "Programs", "AgentRelay", "crypto-pq-draft-v1")
	}
	destination := filepath.Join(directory, name)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", fmt.Errorf("create crypto helper directory: %w", err)
	}

	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate current executable: %w", err)
	}
	companion := filepath.Join(filepath.Dir(executable), name)
	if filepath.Clean(executable) == filepath.Clean(destination) {
		if _, err := os.Stat(destination); err == nil {
			return destination, nil
		}
	}
	if filepath.Clean(executable) != filepath.Clean(destination) {
		if _, err := os.Stat(companion); err == nil {
			if err := installFile(companion, destination); err != nil {
				return "", err
			}
			return destination, nil
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("inspect packaged MLS helper: %w", err)
		}
	}
	if _, err := os.Stat(destination); err == nil {
		return destination, nil
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("inspect installed MLS helper: %w", err)
	}

	moduleRoot, err := findModuleRoot()
	if err != nil {
		return "", fmt.Errorf("MLS helper is not packaged beside the relay executable and %w", err)
	}
	build := exec.Command("cargo", "build", "--locked", "--release", "--manifest-path", filepath.Join(moduleRoot, "client", "crypto", "Cargo.toml"), "--bin", "agent-relay-crypto")
	build.Dir = moduleRoot
	if output, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build MLS crypto helper: %w: %s", err, strings.TrimSpace(string(output)))
	}
	source := filepath.Join(moduleRoot, "client", "crypto", "target", "release", name)
	if err := installFile(source, destination); err != nil {
		return "", err
	}
	return destination, nil
}
