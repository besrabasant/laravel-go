// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"sync"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// Methods that open an MCP session. A stateful client sends initialize and
// then notifications/initialized; a stateless one (protocol 2026-07-28,
// SEP-2575) may send server/discover and needs no handshake at all.
const (
	initializeMethod  = "initialize"
	discoverMethod    = "server/discover"
	initializedMethod = "notifications/initialized"
)

// sessionTracker follows one MCP session from the server's side: the
// agent's handshake, the agent's requests the server has not answered, and
// the server's requests the agent has not answered. A bridge may move to
// another process only while both sets are empty, since an answer in flight
// would otherwise reach a process that no longer waits for it.
type sessionTracker struct {
	mu          sync.Mutex
	inbound     pendingRequests  // the agent's requests, by ID
	outbound    pendingRequests  // the server's requests to the agent, by ID
	opening     *jsonrpc.Request // the latest initialize or server/discover
	initialized *jsonrpc.Request
}

// newSessionTracker returns a tracker for a session not yet initialized.
func newSessionTracker() *sessionTracker {
	return &sessionTracker{inbound: pendingRequests{}, outbound: pendingRequests{}}
}

// received records a message the agent sent to the server.
func (tracker *sessionTracker) received(message jsonrpc.Message) {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	switch message := message.(type) {
	case *jsonrpc.Request:
		tracker.recordHandshake(message)
		tracker.inbound.observe(message)
	case *jsonrpc.Response:
		tracker.outbound.answered(message)
	}
}

// beforeSend records a request the server is about to send, before the
// agent can possibly answer it.
func (tracker *sessionTracker) beforeSend(message jsonrpc.Message) {
	if request, ok := message.(*jsonrpc.Request); ok {
		tracker.mu.Lock()
		tracker.outbound.observe(request)
		tracker.mu.Unlock()
	}
}

// afterSend records an answer only once it was delivered, so the session
// never looks idle while that answer is still on its way.
func (tracker *sessionTracker) afterSend(message jsonrpc.Message) {
	if response, ok := message.(*jsonrpc.Response); ok {
		tracker.mu.Lock()
		tracker.inbound.answered(response)
		tracker.mu.Unlock()
	}
}

// idle reports whether no request on either side waits for an answer. A
// session not opened yet is idle too: its opening request simply reaches
// whichever process serves the agent by then.
func (tracker *sessionTracker) idle() bool {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	return len(tracker.inbound) == 0 && len(tracker.outbound) == 0
}

// handshake returns the agent's opening request (initialize or
// server/discover) and initialized notification; either is nil when the
// agent did not send it.
func (tracker *sessionTracker) handshake() (*jsonrpc.Request, *jsonrpc.Request) {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	return tracker.opening, tracker.initialized
}

// recordHandshake keeps the handshake messages; the caller holds mu.
func (tracker *sessionTracker) recordHandshake(request *jsonrpc.Request) {
	switch request.Method {
	case initializeMethod, discoverMethod:
		tracker.opening = request
	case initializedMethod:
		tracker.initialized = request
	}
}
