// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build release

// Package webassets carries the built web interface inside release builds.
package webassets

import (
	"embed"
	"io/fs"
)

// files is the built web interface, copied here by scripts/package-release.sh.
//
//go:embed all:public
var files embed.FS

// Public is the web interface's public folder.
func Public() fs.FS {
	public, _ := fs.Sub(files, "public")
	return public
}
