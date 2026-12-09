// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package bridgeupgrade

import (
	"errors"
	"fmt"
	"io"

	"golang.org/x/sys/unix"
)

// pollingInput reads a file descriptor only after poll(2) reports it
// readable, and polls a private wake pipe beside it. Interrupt writes to
// that pipe, so a waiting Read returns without calling read(2), and no
// input is ever consumed after an interruption. Only this process reads the
// descriptor, so a readable report means read(2) returns at once.
type pollingInput struct {
	fd        int
	wakeRead  int
	wakeWrite int
}

// newStdinSource returns the agent's input: this process's stdin.
func newStdinSource() (InputSource, error) {
	return newPollingInput(unix.Stdin)
}

// newPollingInput reads fd and opens the wake pipe, closed on exec.
func newPollingInput(fd int) (*pollingInput, error) {
	var wake [2]int
	if err := unix.Pipe2(wake[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		return nil, fmt.Errorf("open the input wake pipe: %w", err)
	}
	return &pollingInput{fd: fd, wakeRead: wake[0], wakeWrite: wake[1]}, nil
}

// Read waits until input arrives or Interrupt is called, then reads once.
func (input *pollingInput) Read(buffer []byte) (int, error) {
	for {
		if err := input.awaitInput(); err != nil {
			return 0, err
		}
		n, err := unix.Read(input.fd, buffer)
		if errors.Is(err, unix.EINTR) || errors.Is(err, unix.EAGAIN) {
			continue
		}
		return readResult(n, err)
	}
}

// Interrupt wakes a waiting Read; a full wake pipe already does.
func (input *pollingInput) Interrupt() error {
	_, err := unix.Write(input.wakeWrite, []byte{1})
	if errors.Is(err, unix.EAGAIN) {
		return nil
	}
	return err
}

// Rearm empties the wake pipe so reads wait for input again.
func (input *pollingInput) Rearm() {
	var drain [64]byte
	for {
		if n, err := unix.Read(input.wakeRead, drain[:]); n <= 0 || err != nil {
			return
		}
	}
}

// awaitInput polls until the input is readable or the wake pipe is; the
// wake pipe wins, so an interrupted read never consumes input.
func (input *pollingInput) awaitInput() error {
	fds := []unix.PollFd{{Fd: int32(input.wakeRead), Events: unix.POLLIN}, {Fd: int32(input.fd), Events: unix.POLLIN}}
	for {
		_, err := unix.Poll(fds, -1)
		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case err != nil:
			return fmt.Errorf("wait for the agent's input: %w", err)
		case fds[0].Revents != 0:
			return ErrInputInterrupted
		case fds[1].Revents != 0:
			return nil
		}
	}
}

// readResult maps read(2) results to io.Reader ones: zero bytes is EOF.
func readResult(n int, err error) (int, error) {
	if err != nil {
		return 0, fmt.Errorf("read the agent's input: %w", err)
	}
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}
