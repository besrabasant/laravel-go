// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"fmt"
	"slices"
)

// CodexThreadNoter leaves an informational note in a Codex thread without
// starting a turn, through the app-server's thread/inject_items request
// (Codex 0.174), which appends items to the thread's model-visible history.
// The note is injected as an assistant message, so it is never read as the
// user's words or as an instruction with more authority than the agent's
// own output. Only a loaded (open) thread is noted, because injecting into
// a closed one would load it.
type CodexThreadNoter struct {
	dialer AppServerDialer
	target CodexTarget
	socket SocketResolver
}

// NewCodexThreadNoter notes target through dialer after socket resolves the
// configured path to an owner-only socket.
func NewCodexThreadNoter(dialer AppServerDialer, target CodexTarget, socket SocketResolver) CodexThreadNoter {
	return CodexThreadNoter{dialer: dialer, target: target, socket: socket}
}

// codexInjectItems is the thread/inject_items request.
type codexInjectItems struct {
	ThreadID string `json:"threadId"`
	Items    []any  `json:"items"`
}

// SendNote injects text into the open thread.
func (noter CodexThreadNoter) SendNote(ctx context.Context, text string) error {
	socket, err := noter.socket.Resolve(noter.target.SocketPath)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, codexOfferTimeout)
	defer cancel()
	conn, err := noter.dialer.Dial(ctx, socket)
	if err != nil {
		return fmt.Errorf("connect to the Codex app-server: %w", err)
	}
	defer conn.Close()
	if err := noter.requireLoaded(ctx, conn); err != nil {
		return err
	}
	return conn.Call(ctx, "thread/inject_items", codexInjectItems{ThreadID: string(noter.target.Thread), Items: []any{codexNoteItem(text)}}, nil)
}

// requireLoaded initializes the connection and checks the thread is open.
func (noter CodexThreadNoter) requireLoaded(ctx context.Context, conn AppServerConnection) error {
	if err := initializeAppServer(ctx, conn); err != nil {
		return err
	}
	loaded, err := listLoadedCodexThreads(ctx, conn)
	if err != nil {
		return err
	}
	if !slices.Contains(loaded, noter.target.Thread) {
		return fmt.Errorf("Codex thread is not open")
	}
	return nil
}

// codexNoteItem is a Responses API assistant message holding text.
func codexNoteItem(text string) map[string]any {
	return map[string]any{
		"type": "message", "role": "assistant",
		"content": []map[string]any{{"type": "output_text", "text": text}},
	}
}
