// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"context"
	"os"
	"os/exec"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ChildStarter starts the new bridge and returns its MCP connection.
// Adapter: [ExecChild].
type ChildStarter interface {
	Start(ctx context.Context) (mcp.Connection, error)
}

// ExecChild runs Path with Args and Env, speaking MCP over its stdin and
// stdout; its stderr is this process's. The child ends when its stdin
// closes, which happens when this process exits.
type ExecChild struct {
	Path string
	Args []string
	Env  []string
}

// Start launches the child and connects to it.
func (child ExecChild) Start(ctx context.Context) (mcp.Connection, error) {
	toChild, childStdin, err := pipePair()
	if err != nil {
		return nil, err
	}
	childStdout, fromChild, err := pipePair()
	if err != nil {
		return nil, err
	}
	command := exec.Command(child.Path, child.Args...)
	command.Env, command.Stdin, command.Stdout, command.Stderr = child.Env, childStdin, childStdout, os.Stderr
	err = command.Start()
	_, _ = childStdin.Close(), childStdout.Close()
	if err != nil {
		return nil, err
	}
	go func() { _ = command.Wait() }()
	return (&mcp.IOTransport{Reader: fromChild, Writer: toChild}).Connect(ctx)
}

// pipePair returns (our write end, child's read end) or, used the other way
// round, (child's write end, our read end).
func pipePair() (*os.File, *os.File, error) {
	reader, writer, err := os.Pipe()
	return writer, reader, err
}
