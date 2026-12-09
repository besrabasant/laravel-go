// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package bridgeupgrade

import (
	"errors"
	"os"
	"testing"
)

// TestInterruptedReadConsumesNoInput interrupts a read and checks input
// written meanwhile is still there after Rearm.
func TestInterruptedReadConsumesNoInput(t *testing.T) {
	input, writer := pipeInput(t)
	_ = input.Interrupt()
	_, _ = writer.WriteString("kept")
	if _, err := input.Read(make([]byte, 8)); !errors.Is(err, ErrInputInterrupted) {
		t.Fatalf("Read = %v, want ErrInputInterrupted", err)
	}
	input.Rearm()
	buffer := make([]byte, 8)
	if n, err := input.Read(buffer); err != nil || string(buffer[:n]) != "kept" {
		t.Fatalf("Read = %q, %v", buffer[:n], err)
	}
}

// pipeInput returns a polling input on a new pipe and the pipe's write end.
func pipeInput(t *testing.T) (*pollingInput, *os.File) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	input, err := newPollingInput(int(reader.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	return input, writer
}
