// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"errors"
	"os"

	"app/internal/relay"
	"app/internal/relay/livesession"
	"app/internal/relay/replydelivery"
)

// recentDeliveryCount is how many journal entries a status shows.
const recentDeliveryCount = 5

// DeliveryStatus is a read-only snapshot of how relay messages reach one
// installation: its open-session registration, its delivery settings, its
// watcher lock file and its latest deliveries. It holds no message text.
type DeliveryStatus struct {
	Registration    *LiveSessionRegistration // Nil when none is usable.
	RegistrationErr error                    // Why there is none.
	Settings        DeliverySettings
	LockPath        string
	Watching        bool // A watch command follows the offer file.
	Recent          []DeliveryRecord
}

// DeliveryRecord is one journal entry as a status shows it.
type DeliveryRecord = turnJournalEntry

// ReadDeliveryStatus gathers the status of an enrolled installation.
func ReadDeliveryStatus(installationID string, client relay.AgentClient) (DeliveryStatus, error) {
	files, err := prepareAutonomousWatcherFiles(installationID)
	if err != nil {
		return DeliveryStatus{}, err
	}
	status := DeliveryStatus{
		LockPath: files.lockPath, Recent: recentDeliveries(files.journalPath, recentDeliveryCount),
		Watching: livesession.NewFileLockPresence(files.liveWatchLockPath).Watching(),
	}
	registration, err := LiveSessionFile{path: files.liveSessionPath, provider: client}.CurrentRegistration()
	if err == nil {
		status.Registration = &registration
	}
	status.RegistrationErr = err
	status.Settings, err = DeliverySettingsFile{path: files.deliverySettingsPath}.Current()
	return status, err
}

// recentDeliveries reads the last count journal entries; a missing or unreadable
// journal shows none.
func recentDeliveries(path string, count int) []DeliveryRecord {
	var entries []DeliveryRecord
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &entries) != nil {
		return nil
	}
	return entries[max(0, len(entries)-count):]
}

// NoLiveSession reports whether err means no session is registered.
func NoLiveSession(err error) bool { return errors.Is(err, replydelivery.ErrNoLiveSession) }
