// SPDX-License-Identifier: MIT
// Version: 1.0.0

package selfupdate

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
)

// ChecksumsAsset is the release asset that lists each archive's SHA-256.
const ChecksumsAsset = "SHA256SUMS"

// ErrChecksumMismatch rejects an archive whose bytes are not the published ones.
var ErrChecksumMismatch = errors.New("the downloaded archive does not match the release's SHA256SUMS; nothing was installed")

// verifyChecksum checks archive against its line in sums ("<hex>  <name>").
func verifyChecksum(sums []byte, name string, archive []byte) error {
	want, ok := checksumFor(string(sums), name)
	if !ok {
		return errors.New("the release's SHA256SUMS has no line for " + name + "; nothing was installed")
	}
	got := sha256.Sum256(archive)
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(got[:])), []byte(want)) != 1 {
		return ErrChecksumMismatch
	}
	return nil
}

// checksumFor finds name's checksum; "*name" (binary mode) also matches.
func checksumFor(sums, name string) (string, bool) {
	for line := range strings.Lines(sums) {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			return strings.ToLower(fields[0]), true
		}
	}
	return "", false
}
