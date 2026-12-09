// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// placeDeliverySettings points files at the user's config directory for the
// delivery settings, because the user writes them by hand and a cache
// cleaner must not silently turn delivery off. Settings an earlier version
// kept in the watcher directory are moved there once.
//
// Example: ~/.config/agent-relay/delivery/<id>.delivery.json
func placeDeliverySettings(files autonomousWatcherFiles) (autonomousWatcherFiles, error) {
	directory, err := prepareDeliverySettingsDirectory()
	if err != nil {
		return files, err
	}
	cached := files.deliverySettingsPath
	files.deliverySettingsPath = filepath.Join(directory, filepath.Base(cached))
	return files, adoptCachedDeliverySettings(cached, files.deliverySettingsPath)
}

// prepareDeliverySettingsDirectory creates the owner-only settings
// directory under the user config directory.
func prepareDeliverySettingsDirectory() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the user config directory: %w", err)
	}
	directory := filepath.Join(configDir, "agent-relay", "delivery")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", fmt.Errorf("create the delivery settings directory: %w", err)
	}
	return directory, secureWatcherDirectory(directory)
}

// adoptCachedDeliverySettings moves the cached file to path when path has
// none yet; a missing cached file is fine, and an existing path is kept.
func adoptCachedDeliverySettings(cached, path string) error {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(cached, path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("move the delivery settings out of the cache: %w", err)
	}
	return nil
}
