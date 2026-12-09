// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import "errors"

// ErrInputInterrupted is what [InputSource.Read] returns after
// [InputSource.Interrupt]; that read consumed no input.
var ErrInputInterrupted = errors.New("reading the agent's input was interrupted")

// errInterruptUnsupported means this platform cannot stop a read of the
// agent's input without losing bytes, so the bridge cannot replace its image.
var errInterruptUnsupported = errors.New("this platform cannot interrupt a read of the agent's input")

// InputSource is the agent's input stream (the bridge's stdin). Once
// Interrupt returns, a waiting or later Read returns [ErrInputInterrupted]
// without consuming input, until Rearm. So after an interrupted read every
// byte the source handed out is in the reader's hands, and the rest is
// still in the stream for whoever reads it next. Adapters: the Linux
// pollingInput, and blockingInput elsewhere, which cannot be interrupted.
type InputSource interface {
	Read(buffer []byte) (int, error)
	Interrupt() error
	Rearm()
}
