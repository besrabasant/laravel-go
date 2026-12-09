// SPDX-License-Identifier: MIT
// Version: 1.0.0

package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
)

// fakeHost publishes one release and records what was installed.
type fakeHost struct {
	release   Release
	files     map[string][]byte
	installed *Payload
}

// newFakeHost publishes 1.2.0 for linux/amd64 with a matching checksum.
func newFakeHost(t *testing.T) *fakeHost {
	t.Helper()
	version, _ := ParseVersion("1.2.0")
	archive := Platform{OS: "linux", Arch: "amd64"}.ArchiveName(version)
	sum := sha256.Sum256([]byte("archive"))
	return &fakeHost{
		release: Release{Version: version, Assets: map[string]string{archive: "a", ChecksumsAsset: "s"}},
		files:   map[string][]byte{"a": []byte("archive"), "s": []byte(hex.EncodeToString(sum[:]) + "  " + archive + "\n")},
	}
}

// Latest returns the release.
func (h *fakeHost) Latest(context.Context) (Release, error) { return h.release, nil }

// Tagged returns the release.
func (h *fakeHost) Tagged(context.Context, Version) (Release, error) { return h.release, nil }

// Fetch serves the files.
func (h *fakeHost) Fetch(_ context.Context, url string) ([]byte, error) { return h.files[url], nil }

// Unpack returns a fixed payload.
func (h *fakeHost) Unpack([]byte, string) (Payload, error) {
	return Payload{Bridge: []byte("bridge"), Helper: []byte("helper")}, nil
}

// Install records the payload.
func (h *fakeHost) Install(payload Payload) (string, error) {
	h.installed = &payload
	return "/bin/agent-relay", nil
}

// updater runs on linux/amd64 at current.
func (h *fakeHost) updater(current string) *Updater {
	return New(h, h, h, h, Platform{OS: "linux", Arch: "amd64"}, current)
}

// TestUpdateInstallsANewerVerifiedRelease and skips an up-to-date one.
func TestUpdateInstallsANewerVerifiedRelease(t *testing.T) {
	host := newFakeHost(t)
	if plan, _ := host.updater("1.2.0").Check(context.Background(), nil); !plan.UpToDate {
		t.Fatal("same version reported as out of date")
	}
	plan, err := host.updater("1.1.9").Check(context.Background(), nil)
	if err != nil || plan.UpToDate {
		t.Fatalf("plan %+v, err %v", plan, err)
	}
	if _, err := host.updater("1.1.9").Apply(context.Background(), plan); err != nil || host.installed == nil {
		t.Fatalf("apply: %v", err)
	}
}

// TestATamperedArchiveIsNotInstalled refuses bytes that miss the checksum.
func TestATamperedArchiveIsNotInstalled(t *testing.T) {
	host := newFakeHost(t)
	host.files["a"] = []byte("tampered")
	plan, _ := host.updater("dev").Check(context.Background(), nil)
	if _, err := host.updater("dev").Apply(context.Background(), plan); !errors.Is(err, ErrChecksumMismatch) || host.installed != nil {
		t.Fatalf("err %v, installed %v", err, host.installed)
	}
}

// TestNoBuildForThisPlatform stops before downloading.
func TestNoBuildForThisPlatform(t *testing.T) {
	host := newFakeHost(t)
	updater := New(host, host, host, host, Platform{OS: "plan9", Arch: "mips"}, "1.0.0")
	if _, err := updater.Check(context.Background(), nil); !errors.Is(err, ErrNoBuildForPlatform) {
		t.Fatalf("err %v", err)
	}
}

// TestVersionsOrderPrereleasesFirst puts 1.2.0-rc.1 before 1.2.0.
func TestVersionsOrderPrereleasesFirst(t *testing.T) {
	rc, _ := ParseVersion("v1.2.0-rc.1")
	final, _ := ParseVersion("1.2.0")
	older, _ := ParseVersion("1.1.10")
	if !final.Newer(rc) || rc.Newer(final) || !rc.Newer(older) || final.String() != "1.2.0" {
		t.Fatal("version order is wrong")
	}
	if _, err := ParseVersion("1.2"); err == nil {
		t.Fatal("accepted 1.2")
	}
}

// TestPinningTheRunningVersionChangesNothing reports it as installed.
func TestPinningTheRunningVersionChangesNothing(t *testing.T) {
	host := newFakeHost(t)
	pinned, _ := ParseVersion("1.2.0")
	if plan, err := host.updater("1.2.0").Check(context.Background(), &pinned); err != nil || !plan.UpToDate {
		t.Fatalf("plan %+v, err %v", plan, err)
	}
}
