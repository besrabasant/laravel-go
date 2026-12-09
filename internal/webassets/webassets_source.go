// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !release

// Package webassets carries the built web interface inside release builds
// (built with -tags release); source builds serve public/ from the checkout.
package webassets

import "io/fs"

// Public is nil: a source build carries no web interface.
func Public() fs.FS { return nil }
