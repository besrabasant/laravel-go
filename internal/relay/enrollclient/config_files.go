// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// writeJSONPrivate serializes local metadata and stores it under user-only permissions.
func writeJSONPrivate(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode private JSON file: %w", err)
	}
	return writePrivate(path, append(data, '\n'))
}

// writePrivate replaces a settings file through a synced, owner-only temporary file.
func writePrivate(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create client config directory: %w", err)
	}
	temporaryPath, err := writeSyncedTemporary(path, data)
	if err != nil {
		return err
	}
	defer os.Remove(temporaryPath)
	return installPrivateFile(temporaryPath, path)
}

// writeSyncedTemporary persists complete file contents before they can replace active settings.
func writeSyncedTemporary(path string, data []byte) (string, error) {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".agent-relay-config-*")
	if err != nil {
		return "", fmt.Errorf("create temporary client config: %w", err)
	}
	if err := populateTemporaryFile(temporary, data); err != nil {
		os.Remove(temporary.Name())
		return "", err
	}
	return temporary.Name(), nil
}

// populateTemporaryFile protects, writes, syncs, and closes the pending settings file.
func populateTemporaryFile(file *os.File, data []byte) error {
	if err := file.Chmod(0600); err != nil {
		return closeAfterError(file, "protect temporary client config", err)
	}
	if _, err := file.Write(data); err != nil {
		return closeAfterError(file, "write client config", err)
	}
	if err := file.Sync(); err != nil {
		return closeAfterError(file, "sync client config", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close client config: %w", err)
	}
	return nil
}

// closeAfterError closes an incomplete temporary file and preserves its original failure.
func closeAfterError(file *os.File, action string, cause error) error {
	_ = file.Close()
	return fmt.Errorf("%s: %w", action, cause)
}

// installPrivateFile atomically moves a complete private file into its client settings path.
func installPrivateFile(temporaryPath, path string) error {
	if err := os.Rename(temporaryPath, path); err == nil {
		return nil
	} else if runtime.GOOS == "windows" {
		return replaceWindowsPrivateFile(temporaryPath, path, err)
	} else {
		return fmt.Errorf("install client config: %w", err)
	}
}

// replaceWindowsPrivateFile handles Windows rename semantics while reporting destructive failures.
func replaceWindowsPrivateFile(temporaryPath, path string, cause error) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("install client config: %w", cause)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("replace client config after rename failed: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("install replacement client config: %w", err)
	}
	return nil
}
