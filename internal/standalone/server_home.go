// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package standalone lets a release binary serve the relay with no source
// checkout: on start it prepares a data folder (configuration with a fresh
// application key, the SQLite database and the web interface), then the
// server runs from there. Files reach the core through a port.
package standalone

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
)

// ErrNoWebInterface means this build carries no web interface to unpack.
var ErrNoWebInterface = errors.New("this build has no web interface; use a release build, or run serve from the source checkout")

// Files (port) is the data folder's file system.
type Files interface {
	Exists(path string) bool
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte, private bool) error
	RemoveAll(path string) error
}

// ServerHome prepares the data folder. Build it with [NewServerHome].
type ServerHome struct {
	files   Files
	assets  fs.FS
	version string
	newKey  func() (string, error)
}

// NewServerHome prepares folders with files; assets is the web interface
// of this build (nil when it has none) and version marks it.
func NewServerHome(files Files, assets fs.FS, version string) ServerHome {
	return ServerHome{files: files, assets: assets, version: version, newKey: newApplicationKey}
}

// Prepare writes the configuration on first start and unpacks the web
// interface when this build's differs from the one unpacked.
func (home ServerHome) Prepare(directory string) error {
	if err := home.ensureConfiguration(directory); err != nil {
		return err
	}
	return home.ensureWebInterface(directory)
}

// ensureConfiguration writes .env once; an existing one is never changed.
func (home ServerHome) ensureConfiguration(directory string) error {
	envPath := filepath.Join(directory, ".env")
	if home.files.Exists(envPath) {
		return nil
	}
	key, err := home.newKey()
	if err != nil {
		return err
	}
	return home.files.WriteFile(envPath, []byte(configuration(directory, key)), true)
}

// ensureWebInterface unpacks the assets unless this version is in place.
func (home ServerHome) ensureWebInterface(directory string) error {
	if home.assets == nil {
		return ErrNoWebInterface
	}
	marker := filepath.Join(directory, "public", ".agent-relay-version")
	if current, err := home.files.ReadFile(marker); err == nil && string(current) == home.version {
		return nil
	}
	if err := home.files.RemoveAll(filepath.Join(directory, "public")); err != nil {
		return err
	}
	if err := home.unpack(filepath.Join(directory, "public")); err != nil {
		return err
	}
	return home.files.WriteFile(marker, []byte(home.version), false)
}

// unpack copies every asset file under target.
func (home ServerHome) unpack(target string) error {
	return fs.WalkDir(home.assets, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(home.assets, name)
		if err != nil {
			return err
		}
		return home.files.WriteFile(filepath.Join(target, filepath.FromSlash(path.Clean(name))), data, false)
	})
}

// newApplicationKey is a random 32-byte key in the framework's format.
func newApplicationKey() (string, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	return "base64:" + base64.StdEncoding.EncodeToString(key), nil
}
