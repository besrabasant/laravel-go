// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"io"
	"testing"
	"time"
)

// fakeInput is an [InputSource] fed chunk by chunk. An interruption wins
// over waiting chunks, which then stay unread like bytes left in a pipe.
type fakeInput struct {
	chunks chan []byte
	wake   chan struct{}
}

// newFakeInput returns an input with nothing to read yet.
func newFakeInput() *fakeInput {
	return &fakeInput{chunks: make(chan []byte, 16), wake: make(chan struct{}, 1)}
}

// Read returns the next chunk, io.EOF once closed, or the interruption.
func (input *fakeInput) Read(buffer []byte) (int, error) {
	select {
	case <-input.wake:
		return 0, ErrInputInterrupted
	default:
	}
	select {
	case chunk, ok := <-input.chunks:
		if !ok {
			return 0, io.EOF
		}
		return copy(buffer, chunk), nil
	case <-input.wake:
		return 0, ErrInputInterrupted
	}
}

// Interrupt wakes a waiting Read.
func (input *fakeInput) Interrupt() error {
	select {
	case input.wake <- struct{}{}:
	default:
	}
	return nil
}

// Rearm clears a pending interruption.
func (input *fakeInput) Rearm() {
	select {
	case <-input.wake:
	default:
	}
}

// send feeds text and waits until the pump has taken it.
func (input *fakeInput) send(t *testing.T, text string) {
	t.Helper()
	input.chunks <- []byte(text)
	for deadline := time.Now().Add(time.Second); len(input.chunks) > 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the pump did not read the input")
		}
	}
}
