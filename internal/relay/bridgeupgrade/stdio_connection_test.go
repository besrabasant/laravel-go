// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// Wire lines an agent sends.
const (
	initializeLine  = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}` + "\n"
	initializedLine = `{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}` + "\n"
	callTwoLine     = `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"a"}}` + "\n"
	callThreeHead   = `{"jsonrpc":"2.0","id":3,"method":"tools`
	callThreeRest   = `/call","params":{"name":"b"}}` + "\n"
)

// TestResumedSessionReplaysTheHandshakeAndKeepsUnreadInput freezes a
// session holding a whole and a half-read call, resumes it in a new
// connection without any new initialize from the agent, and checks both
// calls arrive after the replayed handshake, whose answer stays hidden.
func TestResumedSessionReplaysTheHandshakeAndKeepsUnreadInput(t *testing.T) {
	state := frozenSessionWithUnreadInput(t)
	input, output := newFakeInput(), &syncBuffer{}
	resumed, err := NewStdioConnection(input, output, &state)
	if err != nil {
		t.Fatal(err)
	}
	wantMethods(t, resumed, "initialize", "notifications/initialized", "tools/call")
	input.send(t, callThreeRest)
	wantMethods(t, resumed, "tools/call")
	writeAnswer(t, resumed, 1)
	writeAnswer(t, resumed, 2)
	if got := output.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, `"id":2`) {
		t.Fatalf("agent got %q, want only the answer to call 2", got)
	}
}

// TestFreezeRefusesASessionWithACallInFlight keeps a session running when
// the server has not answered a call yet.
func TestFreezeRefusesASessionWithACallInFlight(t *testing.T) {
	input := newFakeInput()
	conn := initializedConnection(t, input, &syncBuffer{})
	input.send(t, callTwoLine)
	wantMethods(t, conn, "tools/call")
	if _, err := conn.Freeze(); !errors.Is(err, ErrBusy) {
		t.Fatalf("Freeze = %v, want ErrBusy", err)
	}
	writeAnswer(t, conn, 2)
	input.send(t, strings.Replace(callTwoLine, `"id":2`, `"id":4`, 1))
	wantMethods(t, conn, "tools/call")
}

// frozenSessionWithUnreadInput initializes a session, feeds it a whole and
// a partial call it never hands out, and freezes it.
func frozenSessionWithUnreadInput(t *testing.T) ResumeState {
	t.Helper()
	input := newFakeInput()
	conn := initializedConnection(t, input, &syncBuffer{})
	input.send(t, callTwoLine+callThreeHead)
	state, err := conn.Freeze()
	if err != nil {
		t.Fatal(err)
	}
	if string(state.Unread) != callTwoLine+callThreeHead {
		t.Fatalf("unread = %q", state.Unread)
	}
	return state
}

// initializedConnection completes the agent's handshake on a new connection.
func initializedConnection(t *testing.T, input *fakeInput, output *syncBuffer) *StdioConnection {
	t.Helper()
	conn, err := NewStdioConnection(input, output, nil)
	if err != nil {
		t.Fatal(err)
	}
	input.send(t, initializeLine)
	wantMethods(t, conn, "initialize")
	writeAnswer(t, conn, 1)
	input.send(t, initializedLine)
	wantMethods(t, conn, "notifications/initialized")
	return conn
}

// wantMethods reads one request per method, in order.
func wantMethods(t *testing.T, conn *StdioConnection, methods ...string) {
	t.Helper()
	for _, method := range methods {
		message, err := conn.Read(context.Background())
		request, ok := message.(*jsonrpc.Request)
		if err != nil || !ok || request.Method != method {
			t.Fatalf("read %v, %v; want %s", message, err, method)
		}
	}
}

// writeAnswer writes an empty result for the request with id.
func writeAnswer(t *testing.T, conn *StdioConnection, id int64) {
	t.Helper()
	if err := conn.Write(context.Background(), &jsonrpc.Response{ID: request(t, id, "").ID, Result: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
}

// syncBuffer is a bytes.Buffer safe for the pump and the test at once.
type syncBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

// Write appends p.
func (buffer *syncBuffer) Write(p []byte) (int, error) {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.buffer.Write(p)
}

// String returns everything written.
func (buffer *syncBuffer) String() string {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.buffer.String()
}
