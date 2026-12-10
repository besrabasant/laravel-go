// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"testing"
	"time"

	"github.com/zishang520/socket.io/v3/pkg/types"
)

// offlineWake returns a wake source whose connect only counts calls.
func offlineWake(connects *int) *relayWake {
	return &relayWake{ctx: context.Background(), connect: func(context.Context, *relayWake) error {
		*connects++
		return nil
	}}
}

func TestOneSocketServesEverySubscriber(t *testing.T) {
	connects := 0
	wake := offlineWake(&connects)
	first, second := wake.Subscribe(), wake.Subscribe()
	wake.signal()
	for _, wakeups := range []<-chan struct{}{first, second} {
		select {
		case <-wakeups:
		default:
			t.Fatal("a subscriber missed the wake")
		}
	}
	if connects != 1 {
		t.Fatalf("connects = %d, want 1", connects)
	}
}

func TestSocketEventsSetTheConnectionStateAndWake(t *testing.T) {
	connects := 0
	wake := offlineWake(&connects)
	wakeups := wake.Subscribe()
	handlers := socketWakeHandlers(wake)
	handlers["connect"]()
	if !wake.Connected() || len(wakeups) != 1 {
		t.Fatalf("after connect: connected = %v, pending wakes = %d", wake.Connected(), len(wakeups))
	}
	<-wakeups
	handlers["disconnect"]("transport close")
	if wake.Connected() || len(wakeups) != 1 {
		t.Fatalf("after disconnect: connected = %v, pending wakes = %d", wake.Connected(), len(wakeups))
	}
	handlers[types.EventName(autonomousInboxWakeEvent)]()
}

func TestAMissingWakeSourceIsDisconnected(t *testing.T) {
	var wake *relayWake
	if wake.Connected() || wake.Subscribe() != nil {
		t.Fatal("a nil wake source must poll as disconnected and never wake")
	}
}

func TestPollIntervalsDefaultPerState(t *testing.T) {
	defaults, custom := pollIntervals{}, pollIntervals{Connected: 2 * time.Minute, Disconnected: time.Second}
	cases := map[time.Duration]time.Duration{
		defaults.forState(true): DefaultInboxPollConnected, defaults.forState(false): DefaultInboxPollDisconnected,
		custom.forState(true): 2 * time.Minute, custom.forState(false): time.Second,
	}
	for got, want := range cases {
		if got != want {
			t.Fatalf("interval = %v, want %v", got, want)
		}
	}
}

func TestPollWaitsTheIntervalOfTheCurrentState(t *testing.T) {
	connects := 0
	wake := offlineWake(&connects)
	intervals := pollIntervals{Connected: time.Hour, Disconnected: time.Millisecond}
	if !waitForPoll(context.Background(), wake, nil, intervals) {
		t.Fatal("a disconnected wait did not end after its interval")
	}
	wake.setConnected(true)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if waitForPoll(ctx, wake, nil, intervals) {
		t.Fatal("a connected wait ended before its interval")
	}
}
