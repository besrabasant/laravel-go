// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package bridgeupgrade

import (
	"os"
	"strconv"
	"testing"

	"golang.org/x/sys/unix"
)

func TestTheSuccessorRunsInItsOwnSession(t *testing.T) {
	command := DetachedSuccessor{Path: "/bin/true", Args: []string{"true"}}.command(nil)
	if command.SysProcAttr == nil || !command.SysProcAttr.Setsid {
		t.Fatal("the successor shares this process's session, so killing it kills the successor")
	}
	if command.Stdin != os.Stdin || command.Stdout != os.Stdout {
		t.Fatal("the successor does not take over the agent's streams")
	}
}

func TestTheSuccessorReadsTheHandoffAndItsStatusIsMirrored(t *testing.T) {
	fd := handoffWith(t, "resume")
	script := `read line <&"$HANDOFF_FD"; [ "$line" = resume ] && exit 7; exit 1`
	exited := -1
	successor := DetachedSuccessor{Path: "/bin/sh", Args: []string{"sh", "-c", script}, Exit: func(code int) { exited = code }}
	if err := successor.Replace([]string{"HANDOFF_FD=" + strconv.Itoa(fd)}); err != nil {
		t.Fatal(err)
	}
	if exited != 7 {
		t.Fatalf("exit status = %d, want 7 (the successor read the inherited handoff)", exited)
	}
}

func TestASuccessorThatCannotStartIsReported(t *testing.T) {
	successor := DetachedSuccessor{Path: "/nonexistent/agent-relay", Args: []string{"agent-relay"}, Exit: func(int) { t.Fatal("exited") }}
	if err := successor.Replace(nil); err == nil {
		t.Fatal("a missing binary was not reported")
	}
}

// handoffWith writes text and a newline to an inheritable memfd, as
// [InheritedResumeStore] does, and returns its descriptor.
func handoffWith(t *testing.T, text string) int {
	fd, err := unix.MemfdCreate("test-handoff", 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(fd) })
	if err := writeAndRewind(fd, []byte(text+"\n")); err != nil {
		t.Fatal(err)
	}
	return fd
}
