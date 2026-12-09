// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// ErrBusy means a request on either side of the session waited for an
// answer when it was frozen; try again later.
var ErrBusy = errors.New("the MCP session has a request waiting for an answer")

// StdioConnection is the agent's MCP connection over newline-delimited
// JSON-RPC on the bridge's stdin and stdout. Unlike the MCP SDK's stdio
// connection it never decodes ahead: input waits in a [lineQueue] until
// the server asks for it, so the input the server has not seen is known
// exactly. [StdioConnection.Freeze] uses that to hand the session to a new
// process image. JSON-RPC batches, which MCP dropped in 2025-06-18, are not
// supported.
type StdioConnection struct {
	queue   *lineQueue
	pump    *inputPump
	output  io.Writer
	writing chan struct{} // one-slot semaphore: held while writing or frozen
	session *sessionTracker
	replay  replayedAnswer
}

// NewStdioConnection reads source and writes output. With a resume state it
// first reads the saved handshake and unread input, and keeps the answer to
// the replayed opening request from the agent.
func NewStdioConnection(source InputSource, output io.Writer, resume *ResumeState) (*StdioConnection, error) {
	queue := newLineQueue()
	conn := &StdioConnection{queue: queue, pump: newInputPump(source, queue), output: output,
		writing: make(chan struct{}, 1), session: newSessionTracker()}
	if resume != nil {
		if err := conn.prime(*resume); err != nil {
			return nil, err
		}
	}
	conn.pump.start()
	return conn, nil
}

// Read returns the agent's next message, skipping blank lines.
func (conn *StdioConnection) Read(ctx context.Context) (jsonrpc.Message, error) {
	var message jsonrpc.Message
	var decodeErr error
	for message == nil && decodeErr == nil {
		err := conn.queue.next(ctx, func(line []byte) { message, decodeErr = conn.accept(line) })
		if err != nil {
			return nil, err
		}
	}
	return message, decodeErr
}

// Write sends one message to the agent as a single line.
func (conn *StdioConnection) Write(ctx context.Context, message jsonrpc.Message) error {
	conn.session.beforeSend(message)
	if err := conn.deliver(ctx, message); err != nil {
		return err
	}
	conn.session.afterSend(message)
	return nil
}

// Close ends reading; a later Read returns io.EOF once queued input is read.
func (conn *StdioConnection) Close() error {
	conn.queue.finish(io.EOF)
	return nil
}

// SessionID is empty: stdio has no session identifier.
func (conn *StdioConnection) SessionID() string { return "" }

// Freeze stops reading stdin, handing input to the server and writing to
// stdout, and returns what a new image needs to resume the session. It
// returns [ErrBusy] when a request on either side waits for an answer; on
// any error the connection is running again. After a successful Freeze the
// caller replaces the image or calls Thaw.
//
// It waits for a write in progress first, while stdin is still read, so an
// agent that only reads once it could write never deadlocks with it.
func (conn *StdioConnection) Freeze() (ResumeState, error) {
	conn.writing <- struct{}{}
	if err := conn.pump.stop(); err != nil {
		<-conn.writing
		return ResumeState{}, err
	}
	state, err := conn.snapshot()
	if err != nil {
		conn.Thaw()
	}
	return state, err
}

// Thaw undoes Freeze: input is read, handed out and answered again.
func (conn *StdioConnection) Thaw() {
	conn.queue.thaw()
	<-conn.writing
	conn.pump.restart()
}

// snapshot freezes the queue and captures the session; the caller holds
// the output and has stopped the pump.
func (conn *StdioConnection) snapshot() (ResumeState, error) {
	unread, err := conn.queue.freeze()
	if err != nil {
		return ResumeState{}, err
	}
	if !conn.session.idle() {
		return ResumeState{}, ErrBusy
	}
	initialize, initialized := conn.session.handshake()
	return NewResumeState(initialize, initialized, unread)
}

// accept decodes a line the queue hands out and records it, under the
// queue's lock, so a frozen queue never holds a message in transit.
func (conn *StdioConnection) accept(line []byte) (jsonrpc.Message, error) {
	if len(bytes.TrimSpace(line)) == 0 {
		return nil, nil
	}
	message, err := jsonrpc.DecodeMessage(line)
	if err == nil {
		conn.session.received(message)
	}
	return message, err
}

// deliver writes message unless it is the replayed handshake's answer.
func (conn *StdioConnection) deliver(ctx context.Context, message jsonrpc.Message) error {
	if conn.replay.swallows(message) {
		return nil
	}
	data, err := jsonrpc.EncodeMessage(message)
	if err != nil {
		return err
	}
	select {
	case conn.writing <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-conn.writing }()
	_, err = conn.output.Write(append(data, '\n'))
	return err
}

// prime queues the saved handshake and unread input ahead of stdin.
func (conn *StdioConnection) prime(resume ResumeState) error {
	id, err := resume.openingID()
	if err != nil {
		return err
	}
	input, err := resume.primedInput()
	if err != nil {
		return err
	}
	if id.IsValid() {
		conn.replay.expect(id)
	}
	conn.queue.push(input)
	return nil
}
