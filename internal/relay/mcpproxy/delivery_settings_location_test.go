// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"
	"path/filepath"
	"testing"
)

// cachedSettings writes settings to the cache path of a fresh installation
// and points the config directory at a temporary one.
func cachedSettings(t *testing.T, content string) autonomousWatcherFiles {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	files := newAutonomousWatcherFiles(t.TempDir(), "install-1")
	if err := os.WriteFile(files.deliverySettingsPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return files
}

// TestDeliverySettingsLeaveTheCache moves cached settings to the config
// directory.
func TestDeliverySettingsLeaveTheCache(t *testing.T) {
	files := cachedSettings(t, "cached")
	placed, err := placeDeliverySettings(files)
	data, _ := os.ReadFile(placed.deliverySettingsPath)
	if err != nil || string(data) != "cached" || filepath.Dir(placed.deliverySettingsPath) == filepath.Dir(files.deliverySettingsPath) {
		t.Fatalf("placed at %s with %q, %v", placed.deliverySettingsPath, data, err)
	}
}

// TestDeliverySettingsKeepExistingConfig never overwrites settings already
// in the config directory with a stale cached copy.
func TestDeliverySettingsKeepExistingConfig(t *testing.T) {
	files := cachedSettings(t, "current")
	placed, _ := placeDeliverySettings(files)
	if err := os.WriteFile(files.deliverySettingsPath, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := placeDeliverySettings(files); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(placed.deliverySettingsPath); string(data) != "current" {
		t.Fatalf("existing settings overwritten: %q", data)
	}
}
