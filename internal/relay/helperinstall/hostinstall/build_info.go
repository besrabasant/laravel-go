// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package hostinstall adapts the operating system to the helperinstall
// ports: the working directory, build information, files, build commands,
// and install locations.
package hostinstall

import (
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
)

// packageDirectory is this package's directory relative to the checkout
// root, used to derive the root from this file's compile-time path.
var packageDirectory = filepath.Join("internal", "relay", "helperinstall", "hostinstall")

// RuntimeBuildInfo reads the running binary's build information.
type RuntimeBuildInfo struct{}

// MainModulePath returns the main module path recorded in the binary, or ""
// when the binary has no build information.
func (RuntimeBuildInfo) MainModulePath() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.Main.Path
}

// SourceCheckoutRoot derives the checkout the binary was compiled from from
// the absolute path the compiler recorded for this file. `go run .` and a
// plain `go build` record it; a -trimpath build records a module-relative
// path, and then no root is reported.
func (RuntimeBuildInfo) SourceCheckoutRoot() (string, bool) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", false
	}
	return checkoutRootFromSourceFile(filepath.FromSlash(file))
}

// checkoutRootFromSourceFile strips this package's directory from the
// directory of an absolute source file path.
func checkoutRootFromSourceFile(file string) (string, bool) {
	if !filepath.IsAbs(file) {
		return "", false
	}
	directory := filepath.Dir(file)
	suffix := string(filepath.Separator) + packageDirectory
	if !strings.HasSuffix(directory, suffix) {
		return "", false
	}
	return strings.TrimSuffix(directory, suffix), true
}
