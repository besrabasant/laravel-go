package commands

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func installAgentBridge(cryptoHelperPath string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home: %w", err)
	}
	destination := filepath.Join(home, ".local", "bin", "agent-relay")
	if runtime.GOOS == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			return "", fmt.Errorf("LOCALAPPDATA is not set")
		}
		destination = filepath.Join(base, "Programs", "AgentRelay", "agent-relay.exe")
	}

	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate current executable: %w", err)
	}
	if filepath.Clean(executable) != filepath.Clean(destination) && !isWithin(os.TempDir(), executable) {
		if err := installFile(executable, destination); err != nil {
			return "", err
		}
		if err := installAgentCryptoCompanion(destination, cryptoHelperPath); err != nil {
			return "", err
		}
		return destination, nil
	}

	moduleRoot, err := findModuleRoot()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return "", fmt.Errorf("create bridge installation directory: %w", err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(destination), ".agent-relay-build-*")
	if err != nil {
		return "", fmt.Errorf("create temporary bridge path: %w", err)
	}
	temporaryPath := temporary.Name()
	if err := temporary.Close(); err != nil {
		_ = os.Remove(temporaryPath)
		return "", fmt.Errorf("close temporary bridge path: %w", err)
	}
	_ = os.Remove(temporaryPath)

	build := exec.Command("go", "build", "-trimpath", "-o", temporaryPath, ".")
	build.Dir = moduleRoot
	if output, err := build.CombinedOutput(); err != nil {
		_ = os.Remove(temporaryPath)
		return "", fmt.Errorf("build Agent Relay bridge: %w: %s", err, strings.TrimSpace(string(output)))
	}
	if err := os.Chmod(temporaryPath, 0700); err != nil {
		_ = os.Remove(temporaryPath)
		return "", fmt.Errorf("protect Agent Relay bridge: %w", err)
	}
	if err := replaceFile(temporaryPath, destination); err != nil {
		_ = os.Remove(temporaryPath)
		return "", err
	}
	if err := installAgentCryptoCompanion(destination, cryptoHelperPath); err != nil {
		return "", err
	}
	return destination, nil
}

func installAgentCryptoCompanion(bridgePath, cryptoHelperPath string) error {
	name := "agent-relay-crypto"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return installFile(cryptoHelperPath, filepath.Join(filepath.Dir(bridgePath), name))
}

func findModuleRoot() (string, error) {
	directory, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("find current directory: %w", err)
	}
	for {
		if info, err := os.Stat(filepath.Join(directory, "go.mod")); err == nil && !info.IsDir() {
			return directory, nil
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return "", fmt.Errorf("could not find go.mod; run enrollment from the Agent Relay checkout")
		}
		directory = parent
	}
}

func installFile(source, destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return fmt.Errorf("create bridge installation directory: %w", err)
	}
	input, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open current executable: %w", err)
	}
	defer input.Close()
	output, err := os.CreateTemp(filepath.Dir(destination), ".agent-relay-install-*")
	if err != nil {
		return fmt.Errorf("create temporary bridge installation: %w", err)
	}
	temporary := output.Name()
	defer os.Remove(temporary)
	if _, err := io.Copy(output, input); err != nil {
		_ = output.Close()
		return fmt.Errorf("copy Agent Relay executable: %w", err)
	}
	if err := output.Close(); err != nil {
		return fmt.Errorf("close installed Agent Relay executable: %w", err)
	}
	if err := os.Chmod(temporary, 0700); err != nil {
		return fmt.Errorf("protect installed Agent Relay executable: %w", err)
	}
	return replaceFile(temporary, destination)
}

func replaceFile(temporary, destination string) error {
	if err := os.Rename(temporary, destination); err == nil {
		return nil
	} else if runtime.GOOS != "windows" {
		return fmt.Errorf("install Agent Relay bridge: %w", err)
	}
	if _, err := os.Stat(destination); err != nil {
		return fmt.Errorf("install Agent Relay bridge: %w", err)
	}
	if err := os.Remove(destination); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("replace Agent Relay bridge: %w", err)
	}
	if err := os.Rename(temporary, destination); err != nil {
		return fmt.Errorf("install Agent Relay bridge: %w", err)
	}
	return nil
}

func isWithin(parent, path string) bool {
	relative, err := filepath.Rel(parent, path)
	return err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
