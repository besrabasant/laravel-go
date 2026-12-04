package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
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
	versionPath := destination + ".version"
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", fmt.Errorf("create crypto helper directory: %w", err)
	}

	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate current executable: %w", err)
	}
	moduleRoot, err := findModuleRoot()
	if err == nil {
		return installSourceCryptoHelper(moduleRoot, destination, versionPath)
	}

	companion := filepath.Join(filepath.Dir(executable), name)
	if filepath.Clean(executable) != filepath.Clean(destination) {
		if _, statErr := os.Stat(companion); statErr == nil {
			if filesMatch(companion, destination) {
				return destination, nil
			}
			if err := installFile(companion, destination); err != nil {
				return "", err
			}
			_ = os.Remove(versionPath)
			return destination, nil
		} else if !os.IsNotExist(statErr) {
			return "", fmt.Errorf("inspect packaged MLS helper: %w", statErr)
		}
	}
	if _, statErr := os.Stat(destination); statErr == nil {
		return destination, nil
	} else if !os.IsNotExist(statErr) {
		return "", fmt.Errorf("inspect installed MLS helper: %w", statErr)
	}
	return "", fmt.Errorf("MLS helper is not packaged beside the relay executable and %w", err)
}

func installSourceCryptoHelper(moduleRoot, destination, versionPath string) (string, error) {
	name := "agent-relay-crypto"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	version, err := cryptoHelperSourceVersion(moduleRoot)
	if err != nil {
		return "", err
	}
	if installedVersion, err := os.ReadFile(versionPath); err == nil && strings.TrimSpace(string(installedVersion)) == version {
		if _, statErr := os.Stat(destination); statErr == nil {
			return destination, nil
		} else if !os.IsNotExist(statErr) {
			return "", fmt.Errorf("inspect installed MLS helper: %w", statErr)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("inspect installed MLS helper version: %w", err)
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
	if err := writeVersionMarker(versionPath, version); err != nil {
		return "", fmt.Errorf("record installed MLS helper version: %w", err)
	}
	return destination, nil
}

func cryptoHelperSourceVersion(moduleRoot string) (string, error) {
	cryptoRoot := filepath.Join(moduleRoot, "client", "crypto")
	files := []string{
		filepath.Join(cryptoRoot, "Cargo.toml"),
		filepath.Join(cryptoRoot, "Cargo.lock"),
	}
	buildScript := filepath.Join(cryptoRoot, "build.rs")
	if _, err := os.Stat(buildScript); err == nil {
		files = append(files, buildScript)
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("inspect MLS helper build script: %w", err)
	}
	if err := filepath.WalkDir(filepath.Join(cryptoRoot, "src"), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			files = append(files, path)
		}
		return nil
	}); err != nil {
		return "", fmt.Errorf("scan MLS helper source: %w", err)
	}
	sort.Strings(files)
	hash := sha256.New()
	for _, path := range files {
		content, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read MLS helper source: %w", err)
		}
		relative, err := filepath.Rel(cryptoRoot, path)
		if err != nil {
			return "", fmt.Errorf("name MLS helper source: %w", err)
		}
		_, _ = hash.Write([]byte(filepath.ToSlash(relative)))
		_, _ = hash.Write([]byte{0})
		_, _ = hash.Write(content)
		_, _ = hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func filesMatch(left, right string) bool {
	leftHash, err := fileHash(left)
	if err != nil {
		return false
	}
	rightHash, err := fileHash(right)
	return err == nil && leftHash == rightHash
}

func fileHash(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func writeVersionMarker(path, version string) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".agent-relay-crypto-version-*")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if err := file.Chmod(0600); err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.WriteString(version + "\n"); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}
