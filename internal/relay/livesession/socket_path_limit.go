// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"errors"
	"fmt"
	"path/filepath"
)

// maxSocketPathBytes is the longest Unix socket path that binds on every
// supported system: macOS holds 104 bytes including the terminator, Linux
// 108.
const maxSocketPathBytes = 103

// privateBindOverhead is what [ListenOwnerOnly] adds to the socket's
// directory for its temporary bind path: "/.live-", at most ten random
// digits, and "/s".
const privateBindOverhead = len("/.live-") + 10 + len("/s")

// ErrSocketPathTooLong refuses a live-session socket path the system could
// not bind or dial.
var ErrSocketPathTooLong = errors.New("live-session socket path is too long")

// CheckSocketPath refuses a socket path, or the temporary bind path beside
// it, longer than [maxSocketPathBytes].
//
// Example: a 90-byte directory fails, because its bind path needs 109 bytes.
func CheckSocketPath(path string) error {
	longest := max(len(path), len(filepath.Dir(path))+privateBindOverhead)
	if longest > maxSocketPathBytes {
		return fmt.Errorf("%w: needs %d bytes, the limit is %d", ErrSocketPathTooLong, longest, maxSocketPathBytes)
	}
	return nil
}
