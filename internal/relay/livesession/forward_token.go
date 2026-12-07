// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// forwardTokenBytes is the token's random size.
const forwardTokenBytes = 32

// ForwardToken is a random secret a bridge creates each time it starts its
// live-session listener and writes to an owner-only file beside its socket.
// Every forwarded offer must carry it, so a process that can connect to the
// socket but cannot read the user's token file cannot inject offers.
type ForwardToken string

// NewForwardToken returns a fresh random token.
func NewForwardToken() (ForwardToken, error) {
	random := make([]byte, forwardTokenBytes)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate live-session token: %w", err)
	}
	return ForwardToken(hex.EncodeToString(random)), nil
}

// matches compares in constant time.
func (token ForwardToken) matches(candidate string) bool {
	return token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(candidate)) == 1
}

// ForwardTokenPath is the token file of the listener at socketPath.
//
// Example: <dir>/<id>.live-4242.sock.token
func ForwardTokenPath(socketPath string) string {
	return socketPath + ".token"
}

// WriteForwardToken replaces the token file with a new owner-only file.
func WriteForwardToken(path string, token ForwardToken) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove old live-session token: %w", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("create live-session token: %w", err)
	}
	_, writeErr := file.WriteString(string(token))
	return errors.Join(writeErr, file.Close())
}

// readForwardToken reads a token file only after confirming it is an
// owner-only regular file of the current user.
func readForwardToken(path string) (ForwardToken, error) {
	if err := ownerOnlyFile(path); err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 2*forwardTokenBytes+1))
	return ForwardToken(strings.TrimSpace(string(raw))), err
}
