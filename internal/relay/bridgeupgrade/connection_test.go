// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// connectedPair returns both ends of an in-memory MCP connection.
func connectedPair(t *testing.T) (mcp.Connection, mcp.Connection) {
	left, right := mcp.NewInMemoryTransports()
	a, err := left.Connect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	b, err := right.Connect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return a, b
}

// request builds a request; a zero id makes a notification.
func request(t *testing.T, id int64, method string) *jsonrpc.Request {
	request := &jsonrpc.Request{Method: method, Params: []byte(`{}`)}
	if id != 0 {
		var err error
		if request.ID, err = jsonrpc.MakeID(float64(id)); err != nil {
			t.Fatal(err)
		}
	}
	return request
}

// fakeChild answers the replayed handshake, then echoes one request.
func fakeChild(t *testing.T, child mcp.Connection) {
	ctx := context.Background()
	initialize, _ := child.Read(ctx)
	_ = child.Write(ctx, &jsonrpc.Response{ID: initialize.(*jsonrpc.Request).ID, Result: []byte(`{}`)})
	if initialized, _ := child.Read(ctx); initialized.(*jsonrpc.Request).Method != "notifications/initialized" {
		t.Error("child did not get the initialized notification")
	}
	call, _ := child.Read(ctx)
	_ = child.Write(ctx, &jsonrpc.Response{ID: call.(*jsonrpc.Request).ID, Result: []byte(`{"from":"child"}`)})
}

// TestHandOverForwardsTheSessionToTheChild is idle only after the answer,
// replays the handshake, and then routes the agent's calls to the child.
func TestHandOverForwardsTheSessionToTheChild(t *testing.T) {
	ctx := context.Background()
	agent, bridgeSide := connectedPair(t)
	conn := NewConnection(bridgeSide)
	_ = agent.Write(ctx, request(t, 1, "initialize"))
	if _, err := conn.Read(ctx); err != nil || conn.Idle() {
		t.Fatalf("idle with a request in flight (err %v)", err)
	}
	_ = conn.Write(ctx, &jsonrpc.Response{ID: request(t, 1, "").ID, Result: []byte(`{}`)})
	_, _ = agent.Read(ctx)
	_ = agent.Write(ctx, request(t, 0, "notifications/initialized"))
	_, _ = conn.Read(ctx)
	if !conn.Idle() {
		t.Fatal("not idle after the handshake")
	}
	ours, childSide := connectedPair(t)
	go fakeChild(t, childSide)
	if err := conn.HandOver(ctx, ours); err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = conn.Read(ctx) }()
	_ = agent.Write(ctx, request(t, 2, "tools/call"))
	answer, err := agent.Read(ctx)
	if err != nil || string(answer.(*jsonrpc.Response).Result) != `{"from":"child"}` {
		t.Fatalf("answer = %v, %v", answer, err)
	}
}

// TestACancelledRequestDoesNotBlockTheHandover becomes idle once the agent
// cancels a request the server never answers.
func TestACancelledRequestDoesNotBlockTheHandover(t *testing.T) {
	ctx := context.Background()
	agent, bridgeSide := connectedPair(t)
	conn := NewConnection(bridgeSide)
	_ = agent.Write(ctx, request(t, 1, "initialize"))
	_, _ = conn.Read(ctx)
	_ = conn.Write(ctx, &jsonrpc.Response{ID: request(t, 1, "").ID, Result: []byte(`{}`)})
	_, _ = agent.Read(ctx)
	_ = agent.Write(ctx, request(t, 7, "tools/call"))
	_, _ = conn.Read(ctx)
	if conn.Idle() {
		t.Fatal("idle with a call in flight")
	}
	_ = agent.Write(ctx, &jsonrpc.Request{Method: "notifications/cancelled", Params: []byte(`{"requestId":7}`)})
	_, _ = conn.Read(ctx)
	if !conn.Idle() {
		t.Fatal("a cancelled call kept the bridge busy")
	}
}
