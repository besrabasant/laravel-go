// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"context"
	"os"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// StdioTransport serves the agent over this process's stdin and stdout and
// keeps the connection, so the bridge can later freeze it and replace its
// image. Given the state an earlier image of this process saved, it resumes
// that session instead of waiting for a fresh initialize.
//
// Example:
//
//	resume, err := bridgeupgrade.TakeResumeState()
//	transport := bridgeupgrade.NewStdioTransport(resume)
//	err = server.Run(ctx, transport)
type StdioTransport struct {
	resume *ResumeState
	mu     sync.Mutex
	conn   *StdioConnection
}

// NewStdioTransport returns a transport that resumes resume when it is not
// nil. Nothing reads stdin before Connect.
func NewStdioTransport(resume *ResumeState) *StdioTransport {
	return &StdioTransport{resume: resume}
}

// Connect starts reading stdin and keeps the connection.
func (transport *StdioTransport) Connect(context.Context) (mcp.Connection, error) {
	source, err := newStdinSource()
	if err != nil {
		return nil, err
	}
	conn, err := NewStdioConnection(source, os.Stdout, transport.resume)
	if err != nil {
		return nil, err
	}
	transport.mu.Lock()
	transport.conn = conn
	transport.mu.Unlock()
	return conn, nil
}

// Connection returns the open connection, or nil before Connect.
func (transport *StdioTransport) Connection() *StdioConnection {
	transport.mu.Lock()
	defer transport.mu.Unlock()
	return transport.conn
}
