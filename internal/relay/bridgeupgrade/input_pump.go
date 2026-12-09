// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import "errors"

// inputReadSize is how much one read of the agent's input may return.
const inputReadSize = 64 << 10

// inputPump copies an [InputSource] into a [lineQueue] on its own
// goroutine. Every byte it reads reaches the queue before the goroutine
// ends, so once stop returns the queue holds everything taken from the
// source.
type inputPump struct {
	source InputSource
	queue  *lineQueue
	done   chan struct{}
}

// newInputPump returns a pump that is not running yet.
func newInputPump(source InputSource, queue *lineQueue) *inputPump {
	return &inputPump{source: source, queue: queue}
}

// start runs the pump until the input ends or stop interrupts it.
func (pump *inputPump) start() {
	pump.done = make(chan struct{})
	go pump.run(pump.done)
}

// stop interrupts the source and waits until the pump has queued all it read.
func (pump *inputPump) stop() error {
	if err := pump.source.Interrupt(); err != nil {
		return err
	}
	<-pump.done
	return nil
}

// restart rearms the source and runs the pump again after stop.
func (pump *inputPump) restart() {
	pump.source.Rearm()
	pump.start()
}

// run reads until an interruption or the end of input, which it queues.
func (pump *inputPump) run(done chan<- struct{}) {
	defer close(done)
	buffer := make([]byte, inputReadSize)
	for {
		n, err := pump.source.Read(buffer)
		if n > 0 {
			pump.queue.push(buffer[:n])
		}
		if errors.Is(err, ErrInputInterrupted) {
			return
		}
		if err != nil {
			pump.queue.finish(err)
			return
		}
	}
}
