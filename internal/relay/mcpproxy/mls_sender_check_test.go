// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"strings"
	"testing"

	"app/internal/relay/replydelivery"
)

// pinnedKey is the current fingerprint of the peer pinned as "alice".
var pinnedKey = strings.Repeat("ab", 32)

// senderCheckCases are MLS senders checked against the pin {alice, pinnedKey}.
var senderCheckCases = map[string]struct {
	sender MLSSender
	want   bool
}{
	"pinned identity":     {MLSSender{"codex:alice", pinnedKey}, true},
	"other name":          {MLSSender{"codex:mallory", pinnedKey}, false},
	"other key":           {MLSSender{"codex:alice", strings.Repeat("cd", 32)}, false},
	"unknown client":      {MLSSender{"robot:alice", pinnedKey}, false},
	"no proof (old tool)": {MLSSender{}, false},
}

// TestSenderProofRequiresThePinnedIdentityAndKey proves a sender only when
// the MLS credential and signing key match the pin for the relay's sender.
func TestSenderProofRequiresThePinnedIdentityAndKey(t *testing.T) {
	for name, test := range senderCheckCases {
		listing := newInboxListing(false)
		listing.remember([]autonomousMessage{{ID: 7, Protocol: decryptedMLSProtocol, SenderIdentity: test.sender.Identity, SenderFingerprint: test.sender.Fingerprint}})
		check := mlsSenderCheck{listing: listing, pins: fakeGroupRoster{pinName: "alice", pinKey: pinnedKey}}
		proven, _ := check.IsAuthenticatedSender(context.Background(), replydelivery.Message{ID: 7, Sender: 12})
		if proven != test.want {
			t.Errorf("%s: proven %v, want %v", name, proven, test.want)
		}
	}
}

// TestSenderProofFailsClosedWithoutListingOrPin refuses a message that is no
// longer listed and a sender without a pin.
func TestSenderProofFailsClosedWithoutListingOrPin(t *testing.T) {
	listing := newInboxListing(false)
	listing.remember([]autonomousMessage{{ID: 7, Protocol: decryptedMLSProtocol, SenderIdentity: "codex:alice", SenderFingerprint: pinnedKey}})
	for _, check := range []mlsSenderCheck{
		{listing: newInboxListing(false), pins: fakeGroupRoster{pinName: "alice", pinKey: pinnedKey}},
		{listing: listing, pins: fakeGroupRoster{pinErr: errors.New("no pin")}},
	} {
		if proven, err := check.IsAuthenticatedSender(context.Background(), replydelivery.Message{ID: 7, Sender: 12}); proven || err == nil {
			t.Fatalf("proven %v, err %v", proven, err)
		}
	}
}

// TestDecryptOutputWithoutSenderIsUnproven reads an older helper's
// value_hex-only output as a message with no sender proof.
func TestDecryptOutputWithoutSenderIsUnproven(t *testing.T) {
	old, err := decodeDecryptedMessage([]byte(`{"value_hex":"6869"}`))
	if err != nil || string(old.Plaintext) != "hi" || old.Sender.Proven() {
		t.Fatalf("old helper output = %+v, %v", old, err)
	}
	current, err := decodeDecryptedMessage([]byte(`{"value_hex":"6869","sender_identity":"codex:alice","sender_fingerprint":"` + pinnedKey + `"}`))
	if err != nil || current.Sender != (MLSSender{"codex:alice", pinnedKey}) {
		t.Fatalf("helper output = %+v, %v", current, err)
	}
}

// TestRelaySuppliedSenderFieldsAreOverwritten keeps a relay from claiming an
// MLS sender: decryption always replaces both fields.
func TestRelaySuppliedSenderFieldsAreOverwritten(t *testing.T) {
	message := map[string]any{mlsSenderIdentityField: "codex:alice", mlsSenderFingerprintField: pinnedKey}
	decryptedApplicationMessage(message, DecryptedMessage{Plaintext: []byte("hi")})
	if message[mlsSenderIdentityField] != "" || message[mlsSenderFingerprintField] != "" {
		t.Fatalf("relay sender fields survived: %v", message)
	}
}
