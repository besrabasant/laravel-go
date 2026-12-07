// SPDX-License-Identifier: MIT
// Version: 1.0.0

package providersession

import "errors"

// maxSessionIDLength bounds identifiers read from the local session map.
const maxSessionIDLength = 128

// errInvalidSessionID rejects identifiers that are not a single safe file
// name component.
var errInvalidSessionID = errors.New("provider session ID is not a safe identifier")

// SessionID is a provider thread identifier, such as an Antigravity
// conversation UUID or a Claude session UUID. A parsed SessionID is safe to
// use as one path component: it contains only ASCII letters, digits, '-'
// and '_', so it cannot traverse directories.
type SessionID string

// ParseSessionID validates a provider thread identifier read from local
// state before it is used to build a marker path.
func ParseSessionID(raw string) (SessionID, error) {
	if raw == "" || len(raw) > maxSessionIDLength {
		return "", errInvalidSessionID
	}
	for _, character := range raw {
		if !safeSessionIDCharacter(character) {
			return "", errInvalidSessionID
		}
	}
	return SessionID(raw), nil
}

// safeSessionIDCharacter accepts the characters used by provider UUIDs and
// thread IDs.
func safeSessionIDCharacter(character rune) bool {
	switch {
	case character >= 'a' && character <= 'z', character >= 'A' && character <= 'Z':
		return true
	case character >= '0' && character <= '9', character == '-', character == '_':
		return true
	}
	return false
}
