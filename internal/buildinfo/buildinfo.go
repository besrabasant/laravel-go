// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package buildinfo holds what a release build stamps into the binary.
package buildinfo

// Version is the release version, set at build time with
// -ldflags "-X app/internal/buildinfo.Version=1.2.3". Source builds are "dev".
var Version = "dev"

// Repository is the GitHub repository that publishes releases.
var Repository = "besrabasant/laravel-go"

// Released reports whether this binary is a stamped release build.
func Released() bool { return Version != "dev" }
