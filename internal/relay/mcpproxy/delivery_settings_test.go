// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"app/internal/relay/replydelivery"
)

// newTestSettingsFile returns a settings store in a fresh directory.
func newTestSettingsFile(t *testing.T) DeliverySettingsFile {
	t.Helper()
	return DeliverySettingsFile{path: filepath.Join(t.TempDir(), "install-1.delivery.json")}
}

// TestDeliverySettingsDefaultWithoutFile checks that no file means today's
// behaviour: relay-only turns and no unprotected pushes.
func TestDeliverySettingsDefaultWithoutFile(t *testing.T) {
	store := newTestSettingsFile(t)
	policy, err := store.CurrentBackgroundPolicy()
	if err != nil || policy.Mode != replydelivery.BackgroundModeRelayOnly || store.AllowsUnprotectedPush(12) {
		t.Fatalf("policy %+v, err %v", policy, err)
	}
}

// TestDeliverySettingsRoundTrip saves full mode and reads it back.
func TestDeliverySettingsRoundTrip(t *testing.T) {
	store, directory := newTestSettingsFile(t), t.TempDir()
	settings, err := NewDeliverySettingsBuilder().Background(replydelivery.BackgroundModeFull).
		InDirectory(directory).ForBackgroundPeers(12).AllowUnprotectedLive(15).Build()
	if err != nil || store.Save(settings) != nil {
		t.Fatalf("build/save: %v", err)
	}
	policy, err := store.CurrentBackgroundPolicy()
	if err != nil || policy.Mode != replydelivery.BackgroundModeFull || !policy.FullPeers.Contains(12) {
		t.Fatalf("policy %+v, err %v", policy, err)
	}
	if !store.AllowsUnprotectedPush(15) || store.AllowsUnprotectedPush(12) {
		t.Fatal("unprotected allow-list is not separate")
	}
}

// TestDeliverySettingsBuilderRejectsIncompleteOptIns checks every opt-in
// must name its peers and full mode its directory.
func TestDeliverySettingsBuilderRejectsIncompleteOptIns(t *testing.T) {
	builders := []*DeliverySettingsBuilder{
		NewDeliverySettingsBuilder().Background(replydelivery.BackgroundModeFull).ForBackgroundPeers(12),
		NewDeliverySettingsBuilder().Background(replydelivery.BackgroundModeFull).InDirectory(t.TempDir()),
		NewDeliverySettingsBuilder().ForBackgroundPeers(12),
		NewDeliverySettingsBuilder().AllowUnprotectedLive(),
		NewDeliverySettingsBuilder().Background("unrestricted"),
		NewDeliverySettingsBuilder().Background(replydelivery.BackgroundModeFull).InDirectory("relative").ForBackgroundPeers(12),
	}
	for index, builder := range builders {
		if _, err := builder.Build(); err == nil {
			t.Fatalf("builder %d accepted incomplete settings", index)
		}
	}
}

// TestDeliverySettingsMissingDirectory checks a removed directory maps to
// the core's directory-missing error.
func TestDeliverySettingsMissingDirectory(t *testing.T) {
	store, directory := newTestSettingsFile(t), filepath.Join(t.TempDir(), "project")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	settings, _ := NewDeliverySettingsBuilder().Background(replydelivery.BackgroundModeFull).InDirectory(directory).ForBackgroundPeers(12).Build()
	if err := store.Save(settings); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(directory)
	if _, err := store.CurrentBackgroundPolicy(); !errors.Is(err, replydelivery.ErrBackgroundDirectoryMissing) {
		t.Fatalf("err = %v", err)
	}
}

// TestDeliverySettingsTamperedFileFailsClosed checks an invalid file allows
// no unprotected push and is reported by the policy read.
func TestDeliverySettingsTamperedFileFailsClosed(t *testing.T) {
	store := newTestSettingsFile(t)
	tampered := `{"background_mode":"relay_only","allow_unprotected_live":true,"unprotected_live_peers":[]}`
	if err := writeOwnerOnlyFile(store.path, []byte(tampered)); err != nil {
		t.Fatal(err)
	}
	if store.AllowsUnprotectedPush(12) {
		t.Fatal("tampered settings allowed a push")
	}
	if _, err := store.CurrentBackgroundPolicy(); err == nil {
		t.Fatal("tampered settings read as valid")
	}
}

// TestDeliverySettingsWorkPeers keeps the named work peers across a save
// and trusts no one else, nor anyone when the file is missing.
func TestDeliverySettingsWorkPeers(t *testing.T) {
	store := newTestSettingsFile(t)
	if store.AssignsWork(1) {
		t.Fatal("a missing settings file must trust no work peer")
	}
	settings, err := NewDeliverySettingsBuilder().AssignWorkFrom(1).Build()
	if err != nil || store.Save(settings) != nil {
		t.Fatalf("build/save: %v", err)
	}
	if !store.AssignsWork(1) || store.AssignsWork(2) {
		t.Fatalf("work peers after reload: 1=%v 2=%v", store.AssignsWork(1), store.AssignsWork(2))
	}
}
