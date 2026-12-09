// SPDX-License-Identifier: MIT
// Version: 1.0.0

package hostupdate

import (
	"os"
	"path/filepath"
	"runtime"

	"app/internal/relay/helperinstall"
	"app/internal/relay/helperinstall/hostinstall"
	"app/internal/relay/selfupdate"
)

// FileInstaller (adapter) replaces the installed bridge, puts the new
// helper beside it, and installs that helper where bridges run it.
type FileInstaller struct {
	bridge helperinstall.BridgeLayout
	helper helperinstall.HelperLayout
}

// NewFileInstaller targets this host's install locations.
func NewFileInstaller() (FileInstaller, error) {
	bridge, err := hostinstall.BridgeLayoutForHost()
	if err != nil {
		return FileInstaller{}, err
	}
	helper, err := hostinstall.HelperLayoutForHost()
	return FileInstaller{bridge: bridge, helper: helper}, err
}

// Install writes both programs and returns the bridge's path.
func (installer FileInstaller) Install(payload selfupdate.Payload) (string, error) {
	destination := installer.bridge.Destination
	companion := filepath.Join(filepath.Dir(destination), installer.bridge.HelperName)
	if err := replaceExecutable(companion, payload.Helper); err != nil {
		return "", err
	}
	if err := replaceExecutable(destination, payload.Bridge); err != nil {
		return "", err
	}
	layout := installer.helper
	layout.Executable, layout.Companion = destination, companion
	files := hostinstall.OSFiles{}
	_, err := helperinstall.NewHelperInstaller(files, files, hostinstall.ExecRunner{}, layout).InstallReleased()
	return destination, err
}

// replaceExecutable writes data beside path and renames it over path, so a
// running program keeps its old file. Windows cannot replace a running
// program, so its old file is moved aside first.
func replaceExecutable(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temporary := path + ".new"
	_ = os.Remove(temporary)
	if err := os.WriteFile(temporary, data, 0o755); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		_ = os.Remove(path + ".old")
		_ = os.Rename(path, path+".old")
	}
	return os.Rename(temporary, path)
}
