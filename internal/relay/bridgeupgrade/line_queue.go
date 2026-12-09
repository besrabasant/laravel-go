// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"bytes"
	"context"
	"errors"
	"sync"
)

// maxLineLength bounds one line of agent input, like the MCP SDK's stdio
// transport, so a client that never sends a newline cannot grow it forever.
const maxLineLength = 16 << 20

// errLineTooLong ends the input when one message exceeds [maxLineLength].
var errLineTooLong = errors.New("an MCP message from the agent exceeded 16 MiB")

// lineQueue holds the agent's input between the stdin reader and the MCP
// server: complete lines in arrival order, then an incomplete tail. The
// server takes whole lines only, so what the queue holds is exactly the
// input the server has not seen. While frozen it hands out nothing, which
// keeps that set fixed for a snapshot.
type lineQueue struct {
	mu      sync.Mutex
	lines   [][]byte // complete lines, without their newline
	tail    []byte   // bytes after the last newline
	end     error    // why input ended; returned once the lines run out
	frozen  bool
	changed chan struct{} // closed and replaced on every change
}

// newLineQueue returns an empty, open queue.
func newLineQueue() *lineQueue {
	return &lineQueue{changed: make(chan struct{})}
}

// push appends input and splits complete lines off the tail.
func (queue *lineQueue) push(data []byte) {
	queue.mu.Lock()
	defer queue.mu.Unlock()
	queue.tail = append(queue.tail, data...)
	for end := bytes.IndexByte(queue.tail, '\n'); end >= 0; end = bytes.IndexByte(queue.tail, '\n') {
		queue.lines = append(queue.lines, bytes.Clone(queue.tail[:end]))
		queue.tail = queue.tail[end+1:]
	}
	if len(queue.tail) > maxLineLength && queue.end == nil {
		queue.end = errLineTooLong
	}
	queue.broadcast()
}

// finish records why input ended; queued lines are still handed out first.
func (queue *lineQueue) finish(err error) {
	queue.mu.Lock()
	defer queue.mu.Unlock()
	if queue.end == nil {
		queue.end = err
	}
	queue.broadcast()
}

// next waits for the next complete line and passes it to accept while
// still holding the lock, so freeze never runs between taking a line and
// accepting it. It returns the end of input, or ctx's error, instead.
func (queue *lineQueue) next(ctx context.Context, accept func(line []byte)) error {
	for {
		wait, err := queue.take(accept)
		if wait == nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-wait:
		}
	}
}

// take accepts a line or returns the end of input, or else the channel to
// wait on.
func (queue *lineQueue) take(accept func(line []byte)) (<-chan struct{}, error) {
	queue.mu.Lock()
	defer queue.mu.Unlock()
	switch {
	case queue.frozen:
		return queue.changed, nil
	case len(queue.lines) > 0:
		accept(queue.lines[0])
		queue.lines = queue.lines[1:]
		return nil, nil
	case queue.end != nil:
		return nil, queue.end
	}
	return queue.changed, nil
}

// freeze stops handing out lines and returns every byte not handed out yet,
// exactly as it arrived. It fails once input has ended.
func (queue *lineQueue) freeze() ([]byte, error) {
	queue.mu.Lock()
	defer queue.mu.Unlock()
	if queue.end != nil {
		return nil, queue.end
	}
	queue.frozen = true
	var unread bytes.Buffer
	for _, line := range queue.lines {
		unread.Write(line)
		unread.WriteByte('\n')
	}
	unread.Write(queue.tail)
	return unread.Bytes(), nil
}

// thaw hands out lines again.
func (queue *lineQueue) thaw() {
	queue.mu.Lock()
	defer queue.mu.Unlock()
	queue.frozen = false
	queue.broadcast()
}

// broadcast wakes every waiter; the caller holds mu.
func (queue *lineQueue) broadcast() {
	close(queue.changed)
	queue.changed = make(chan struct{})
}
