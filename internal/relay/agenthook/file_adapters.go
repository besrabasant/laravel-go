// SPDX-License-Identifier: MIT
// Version: 1.0.0

package agenthook

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"time"

	"app/internal/relay/livesession"
)

// announcedLimit bounds the remembered message IDs.
const announcedLimit = 100

// OfferFile reads the installation's offer file (at most 64 KiB, since the
// relay starts it over past that). A missing file has no offers.
type OfferFile struct{ Path string }

// Recent returns every well-formed offer in the file.
func (file OfferFile) Recent() ([]Offer, error) {
	data, err := os.ReadFile(file.Path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	var offers []Offer
	for _, line := range bytes.Split(data, []byte{'\n'}) {
		var offer livesession.WatchFileOffer
		if json.Unmarshal(line, &offer) == nil && offer.MessageID > 0 {
			offers = append(offers, Offer{MessageID: offer.MessageID, Sender: offer.SenderName(), OfferedAt: offer.OfferedAt})
		}
	}
	return offers, err
}

// AnnouncedFile keeps the last announced message IDs in an owner-only JSON
// file. An unreadable file counts as empty, so a notice may repeat but is
// never lost.
type AnnouncedFile struct{ Path string }

// Seen reports whether the message was announced.
func (file AnnouncedFile) Seen(messageID int64) bool {
	return slices.Contains(file.load(), messageID)
}

// Mark adds the IDs and keeps the newest ones.
func (file AnnouncedFile) Mark(messageIDs []int64) error {
	ids := append(file.load(), messageIDs...)
	ids = ids[max(0, len(ids)-announcedLimit):]
	data, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	if err := os.WriteFile(file.Path, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(file.Path, 0o600)
}

// load reads the stored IDs.
func (file AnnouncedFile) load() []int64 {
	var ids []int64
	if data, err := os.ReadFile(file.Path); err == nil {
		_ = json.Unmarshal(data, &ids)
	}
	return ids
}

// SystemClock is the real clock.
type SystemClock struct{}

// Now returns the current time.
func (SystemClock) Now() time.Time { return time.Now() }
