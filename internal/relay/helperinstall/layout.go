// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"path/filepath"
	"strings"
)

// HelperLayout names the files involved in installing the MLS helper. The
// host adapter computes it; the core never reads the environment itself.
type HelperLayout struct {
	BinaryName    string // Helper file name, with ".exe" on Windows.
	Destination   string // Installed helper the bridge runs.
	VersionMarker string // Source hash of a helper built from a checkout.
	Companion     string // Helper packaged beside the running executable.
	Executable    string // The running executable.
}

// BridgeLayout names the files involved in installing the MCP bridge.
type BridgeLayout struct {
	Destination        string // Installed bridge the MCP client configuration starts.
	Executable         string // The running executable.
	TemporaryDirectory string // OS temporary directory; `go run` builds land below it.
	HelperName         string // Companion helper name placed beside the bridge.
}

// CompanionDestination is where the bridge expects its companion helper.
func (layout BridgeLayout) CompanionDestination() string {
	return filepath.Join(filepath.Dir(layout.Destination), layout.HelperName)
}

// executableIsInstalled reports whether the running executable is the
// installed bridge itself.
func (layout BridgeLayout) executableIsInstalled() bool {
	return samePath(layout.Executable, layout.Destination)
}

// executableIsPersistent reports whether the running executable can be
// copied as the bridge: it is neither the destination nor a temporary
// `go run` build.
func (layout BridgeLayout) executableIsPersistent() bool {
	return !layout.executableIsInstalled() && !isWithin(layout.TemporaryDirectory, layout.Executable)
}

// samePath compares two lexically cleaned paths.
func samePath(left, right string) bool {
	return filepath.Clean(left) == filepath.Clean(right)
}

// isWithin reports whether path lies strictly below parent.
func isWithin(parent, path string) bool {
	relative, err := filepath.Rel(parent, path)
	return err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
