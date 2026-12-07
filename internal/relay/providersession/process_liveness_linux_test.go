// SPDX-License-Identifier: MIT
// Version: 1.0.0

package providersession

import (
	"os"
	"strings"
	"testing"
)

// TestSystemLivenessMatchesOwnStartTime checks the /proc reader against the
// test process itself, so no other process is inspected.
func TestSystemLivenessMatchesOwnStartTime(t *testing.T) {
	stat, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	liveness := systemProcessLiveness{}
	if !liveness.Running(os.Getpid(), fields[19]) {
		t.Fatal("own process not recognised as running")
	}
	if liveness.Running(os.Getpid(), fields[19]+"0") {
		t.Fatal("a different start time matched the own process")
	}
}
