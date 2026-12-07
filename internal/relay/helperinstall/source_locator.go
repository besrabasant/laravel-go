// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"fmt"
	"path/filepath"
)

// SourceOrigin records how a candidate checkout was chosen. It decides how
// much the verifier must prove before building from it.
type SourceOrigin int

const (
	// OriginWorkingDirectory is the nearest go.mod above the current
	// directory. Any program may start this process anywhere, so this
	// origin is accepted only when it is the checkout the binary was built
	// from.
	OriginWorkingDirectory SourceOrigin = iota + 1
	// OriginExplicitFlag is a path the user named with --source.
	OriginExplicitFlag
)

// String returns a label for diagnostics.
func (origin SourceOrigin) String() string {
	if origin == OriginExplicitFlag {
		return "--source"
	}
	return "working directory"
}

// SourceCandidate is a directory that may be an Agent Relay checkout.
type SourceCandidate struct {
	Root   string       // Directory holding go.mod.
	Origin SourceOrigin // How Root was chosen.
}

// SourceLocator finds the candidate checkout for a user-run install.
type SourceLocator struct {
	directory WorkingDirectory // Start of implicit discovery.
	files     CheckoutReader   // Used to find go.mod.
}

// NewSourceLocator returns a locator over the given ports.
func NewSourceLocator(directory WorkingDirectory, files CheckoutReader) SourceLocator {
	return SourceLocator{directory: directory, files: files}
}

// Locate returns the explicit source when one is given, else the nearest
// directory with a go.mod above the working directory. found is false when
// neither exists; that is not an error.
func (locator SourceLocator) Locate(explicit string) (candidate SourceCandidate, found bool, err error) {
	if explicit != "" {
		return SourceCandidate{Root: explicit, Origin: OriginExplicitFlag}, true, nil
	}
	start, err := locator.directory.Getwd()
	if err != nil {
		return SourceCandidate{}, false, fmt.Errorf("find current directory: %w", err)
	}
	root, found, err := locator.moduleRootAbove(start)
	return SourceCandidate{Root: root, Origin: OriginWorkingDirectory}, found, err
}

// moduleRootAbove walks from directory to the filesystem root and returns
// the first directory that contains go.mod.
func (locator SourceLocator) moduleRootAbove(directory string) (string, bool, error) {
	for {
		present, err := locator.files.Exists(filepath.Join(directory, "go.mod"))
		if err != nil || present {
			return directory, present, err
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return "", false, nil
		}
		directory = parent
	}
}
