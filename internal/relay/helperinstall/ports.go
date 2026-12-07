// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package helperinstall decides where the local MLS crypto helper and the MCP
// bridge executable come from, and installs them.
//
// The helper holds the keyring-protected MLS storage key, so its origin is a
// security boundary. Starting the bridge only ever uses a released helper:
// the one packaged beside the running executable, or the one already
// installed. Building from source happens only in a user-run command
// (enrollment or crypto refresh) and only from a checkout that
// [CheckoutVerifier] accepts. The core reaches the host only through the
// ports in this file; package hostinstall provides the OS adapters.
package helperinstall

import "context"

// WorkingDirectory reports the process's current directory. It is the only
// input to implicit checkout discovery and is never trusted on its own.
// Adapter: os.Getwd.
type WorkingDirectory interface {
	Getwd() (string, error)
}

// BuildInfo describes the running binary. MainModulePath is the main
// module's path from its build information. SourceCheckoutRoot is the
// absolute checkout directory the binary was compiled from, and false when
// the build stripped paths (for example with -trimpath).
type BuildInfo interface {
	MainModulePath() string
	SourceCheckoutRoot() (string, bool)
}

// CommandRunner runs a build program in directory and returns an error that
// includes the program's output when it fails. Cancelling ctx stops it.
type CommandRunner interface {
	Run(ctx context.Context, directory, program string, args ...string) error
}

// CheckoutReader reads a candidate source checkout. ResolvePath returns an
// absolute path with symbolic links resolved, so two spellings of one
// directory compare equal. ListFiles returns every regular file below
// directory, recursively.
type CheckoutReader interface {
	ReadFile(path string) ([]byte, error)
	Exists(path string) (bool, error)
	ResolvePath(path string) (string, error)
	ListFiles(directory string) ([]string, error)
}

// ExecutableStore places executables and their version markers.
// InstallExecutable copies source to destination with owner-only execute
// permission and replaces destination atomically where the OS allows.
// ReserveTemporaryPath returns an unused path in directory for a build
// output.
type ExecutableStore interface {
	Exists(path string) (bool, error)
	ReadFile(path string) ([]byte, error)
	SameContent(left, right string) bool
	InstallExecutable(source, destination string) error
	WriteFileAtomic(path string, content []byte) error
	Remove(path string) error
	ReserveTemporaryPath(directory string) (string, error)
}
