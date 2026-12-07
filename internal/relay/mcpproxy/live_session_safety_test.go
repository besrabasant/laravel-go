// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package mcpproxy

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// desktopRegistration is a valid desktop-only registration line.
const desktopRegistration = `{"provider":"antigravity","peers":[12],"channels":["desktop"]}`

// TestRegistrationFileMustStayOwnerOnly refuses a registration that became
// readable by others, and a symlink to one, at every read.
func TestRegistrationFileMustStayOwnerOnly(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "live.json")
	store := LiveSessionFile{path: path, provider: relay.ClientAntigravity}
	if err := os.WriteFile(path, []byte(desktopRegistration), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CurrentRegistration(); err != nil {
		t.Fatalf("owner-only registration refused: %v", err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CurrentRegistration(); err == nil {
		t.Fatal("group-readable registration accepted")
	}
	link := LiveSessionFile{path: filepath.Join(directory, "link.json"), provider: relay.ClientAntigravity}
	if os.Chmod(path, 0600) != nil || os.Symlink(path, link.path) != nil {
		t.Fatal("prepare symlink")
	}
	if _, err := link.CurrentRegistration(); err == nil {
		t.Fatal("symlinked registration accepted")
	}
}

// TestWatcherDirectoryIsTightenedAndSymlinksRefused restricts a looser
// existing directory to 0700 and refuses a symlink in its place.
func TestWatcherDirectoryIsTightenedAndSymlinksRefused(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "watcher")
	if err := os.Mkdir(directory, 0755); err != nil {
		t.Fatal(err)
	}
	if err := secureWatcherDirectory(directory); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(directory); info.Mode().Perm() != 0700 {
		t.Fatalf("directory mode = %v", info.Mode().Perm())
	}
	link := filepath.Join(t.TempDir(), "link")
	if os.Symlink(directory, link) != nil || secureWatcherDirectory(link) == nil {
		t.Fatal("symlinked watcher directory accepted")
	}
}

// TestRepeatedChannelsAreRefused keeps a registration from naming the
// desktop channel twice.
func TestRepeatedChannelsAreRefused(t *testing.T) {
	for _, channels := range [][]LiveChannel{{LiveChannelDesktop, LiveChannelDesktop}, {LiveChannelClaude, LiveChannelDesktop, LiveChannelDesktop}} {
		if supportedLiveChannels(relay.ClientClaude, channels) {
			t.Errorf("channels %v accepted", channels)
		}
	}
}

// countingDesktop is a desktop notifier fake that counts notifications.
type countingDesktop struct{ shown int }

// Offer counts the notification.
func (desktop *countingDesktop) Offer(context.Context, replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	desktop.shown++
	return replydelivery.LiveOffered, nil
}

// TestDesktopOnlyNotifiesWithoutHoldingTheMessage reports that nothing can
// claim the message after the notification is shown.
func TestDesktopOnlyNotifiesWithoutHoldingTheMessage(t *testing.T) {
	desktop := &countingDesktop{}
	offer, err := notifyOnly(t.Context(), desktop, replydelivery.LiveMessage{})
	if err != nil || offer != replydelivery.LiveNotifiedOnly || desktop.shown != 1 {
		t.Fatalf("offer = %v, %v, shown %d", offer, err, desktop.shown)
	}
}
