// SPDX-License-Identifier: MIT
// Version: 1.0.0

package standalone

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// memoryFiles is an in-memory Files fake.
type memoryFiles map[string]string

// Exists reports a stored file.
func (files memoryFiles) Exists(path string) bool { _, ok := files[path]; return ok }

// ReadFile returns a stored file.
func (files memoryFiles) ReadFile(path string) ([]byte, error) {
	data, ok := files[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(data), nil
}

// WriteFile stores a file.
func (files memoryFiles) WriteFile(path string, data []byte, _ bool) error {
	files[path] = string(data)
	return nil
}

// RemoveAll drops path and everything under it.
func (files memoryFiles) RemoveAll(path string) error {
	for name := range files {
		if name == path || strings.HasPrefix(name, path+string(filepath.Separator)) {
			delete(files, name)
		}
	}
	return nil
}

// assets is a web interface with one built file.
var assets = fstest.MapFS{"build/manifest.json": {Data: []byte("{}")}}

// TestFirstStartWritesConfigurationOnce keeps the key across restarts.
func TestFirstStartWritesConfigurationOnce(t *testing.T) {
	files := memoryFiles{}
	home := NewServerHome(files, assets, "1.0.0")
	if err := home.Prepare("/data"); err != nil {
		t.Fatal(err)
	}
	first := files[filepath.Join("/data", ".env")]
	_ = home.Prepare("/data")
	if !strings.Contains(first, "APP_KEY=base64:") || files[filepath.Join("/data", ".env")] != first {
		t.Fatalf(".env changed or has no key: %q", first)
	}
}

// TestANewVersionReplacesTheWebInterface removes files the old one had.
func TestANewVersionReplacesTheWebInterface(t *testing.T) {
	files := memoryFiles{}
	stale := filepath.Join("/data", "public", "build", "old.js")
	_ = NewServerHome(files, assets, "1.0.0").Prepare("/data")
	files[stale] = "old"
	_ = NewServerHome(files, assets, "1.0.0").Prepare("/data")
	if !files.Exists(stale) {
		t.Fatal("same version unpacked again")
	}
	_ = NewServerHome(files, assets, "1.1.0").Prepare("/data")
	if files.Exists(stale) || !files.Exists(filepath.Join("/data", "public", "build", "manifest.json")) {
		t.Fatalf("files after upgrade: %v", files)
	}
}

// TestABuildWithoutTheInterfaceSaysSo stops with a clear error.
func TestABuildWithoutTheInterfaceSaysSo(t *testing.T) {
	if err := NewServerHome(memoryFiles{}, nil, "dev").Prepare("/data"); !errors.Is(err, ErrNoWebInterface) {
		t.Fatalf("err %v", err)
	}
}
