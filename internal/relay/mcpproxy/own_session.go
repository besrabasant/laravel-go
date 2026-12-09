// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"strconv"
	"sync/atomic"
)

// relaySessionHeader carries this bridge's session proof to the relay,
// "<session-id>:<secret>" (see the relay's mcpserver.SessionHeader).
const relaySessionHeader = "X-Relay-Session"

// ownSession is the session this bridge registered for the agent window it
// serves. Every relay call of this process carries it, so the relay routes
// messages targeted to this window here and nowhere else. It stays empty in
// background child bridges and against a relay without sessions.
var ownSession atomic.Pointer[sessionCredential]

// sessionCredential is a registered session and its secret.
type sessionCredential struct {
	ID     int64  `json:"id"`
	Secret string `json:"secret"`
	// ProviderKey is the provider session the credential is for.
	ProviderKey string `json:"-"`
}

// header is the X-Relay-Session value.
func (credential *sessionCredential) header() string {
	return strconv.FormatInt(credential.ID, 10) + ":" + credential.Secret
}

// ownSessionID returns this bridge's session, or 0 when it has none.
func ownSessionID() int64 {
	if credential := ownSession.Load(); credential != nil {
		return credential.ID
	}
	return 0
}
