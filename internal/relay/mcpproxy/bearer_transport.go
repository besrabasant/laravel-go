// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"net/http"
	"time"
)

// bearerTransport authenticates every relay request with the agent's
// bearer token and, once registered, this bridge's session proof. A
// successful response is recorded in [relayActivity], which lets the
// session heartbeat skip intervals that already had relay traffic.
type bearerTransport struct {
	base  http.RoundTripper
	token string
}

// RoundTrip sends a copy of request with the credentials added.
func (transport bearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header = request.Header.Clone()
	if clone.Header == nil {
		clone.Header = make(http.Header)
	}
	clone.Header.Set("Authorization", "Bearer "+transport.token)
	if credential := ownSession.Load(); credential != nil {
		clone.Header.Set(relaySessionHeader, credential.header())
	}
	response, err := transport.base.RoundTrip(clone)
	if err == nil && response.StatusCode < http.StatusBadRequest {
		relayActivity.record(time.Now())
	}
	return response, err
}
