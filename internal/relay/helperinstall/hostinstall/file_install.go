// SPDX-License-Identifier: MIT
// Version: 1.0.0

package hostinstall

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

// InstallExecutable copies source to destination through a temporary file
// in the destination directory, marks it owner-executable, and renames it
// into place. On Windows a running destination cannot be renamed over, so
// the old file is removed first.
func (OSFiles) InstallExecutable(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open %s: %w", filepath.Base(source), err)
	}
	defer input.Close()
	return writeThenReplace(destination, 0700, func(output io.Writer) error {
		_, err := io.Copy(output, input)
		return err
	})
}

// WriteFileAtomic writes content to path through a temporary file and a
// rename, owner-readable only.
func (OSFiles) WriteFileAtomic(path string, content []byte) error {
	return writeThenReplace(path, 0600, func(output io.Writer) error {
		_, err := output.Write(content)
		return err
	})
}

// writeThenReplace writes a temporary sibling of destination with mode and
// renames it over destination.
func writeThenReplace(destination string, mode os.FileMode, write func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return fmt.Errorf("create installation directory: %w", err)
	}
	output, err := os.CreateTemp(filepath.Dir(destination), ".agent-relay-install-*")
	if err != nil {
		return fmt.Errorf("create temporary installation file: %w", err)
	}
	temporary := output.Name()
	defer os.Remove(temporary)
	if err := writeAndClose(output, mode, write); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(destination), err)
	}
	return replaceFile(temporary, destination)
}

// writeAndClose sets the mode, writes, and closes output.
func writeAndClose(output *os.File, mode os.FileMode, write func(io.Writer) error) error {
	if err := output.Chmod(mode); err != nil {
		_ = output.Close()
		return err
	}
	if err := write(output); err != nil {
		_ = output.Close()
		return err
	}
	return output.Close()
}

// replaceFile renames temporary over destination.
func replaceFile(temporary, destination string) error {
	err := os.Rename(temporary, destination)
	if err == nil || runtime.GOOS != "windows" {
		return wrapInstallError(err, destination)
	}
	if err := os.Remove(destination); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("replace %s: %w", filepath.Base(destination), err)
	}
	return wrapInstallError(os.Rename(temporary, destination), destination)
}

// wrapInstallError names the destination in a rename failure.
func wrapInstallError(err error, destination string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("install %s: %w", filepath.Base(destination), err)
}
