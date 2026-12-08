// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"fmt"
	"os"
)

// OwnerOnlyAppendFile is the [OfferLineWriter] over a file readable only by
// the current user. It starts the file over once it passes maxBytes, so it
// never grows without bound; a watcher following it by name (tail -F) sees
// the truncation and keeps reading.
type OwnerOnlyAppendFile struct {
	path     string
	maxBytes int64
}

// NewOwnerOnlyAppendFile appends to path and truncates it past maxBytes.
func NewOwnerOnlyAppendFile(path string, maxBytes int64) OwnerOnlyAppendFile {
	return OwnerOnlyAppendFile{path: path, maxBytes: maxBytes}
}

// AppendLine writes line and a newline in one write.
func (file OwnerOnlyAppendFile) AppendLine(line []byte) error {
	handle, err := os.OpenFile(file.path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open the offer file: %w", err)
	}
	defer handle.Close()
	if err := file.prepare(handle); err != nil {
		return err
	}
	_, err = handle.Write(append(line, '\n'))
	return err
}

// prepare keeps the file owner-only and starts it over when it is too big.
func (file OwnerOnlyAppendFile) prepare(handle *os.File) error {
	if err := handle.Chmod(0o600); err != nil {
		return fmt.Errorf("protect the offer file: %w", err)
	}
	info, err := handle.Stat()
	if err != nil || info.Size() <= file.maxBytes {
		return err
	}
	return handle.Truncate(0)
}
