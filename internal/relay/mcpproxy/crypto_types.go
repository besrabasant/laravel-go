// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"time"
)

// lifecycleMessageKind determines which authenticated MLS lifecycle operation receives an envelope.
type lifecycleMessageKind uint8

// Lifecycle kinds have stable four-byte routing prefixes that are not cryptographic framing.
const (
	lifecycleWelcome lifecycleMessageKind = iota + 1
	lifecycleCommit
	lifecycleRemoval
	lifecycleIdentityCommit
)

// Refresh intervals keep published one-time KeyPackages available to offline peers.
const (
	keyPackageRefreshInterval      = 24 * time.Hour
	keyPackageRefreshRetryInterval = 5 * time.Minute
	keyPackageRefreshTimeout       = 15 * time.Second
)

// prefix returns the local routing tag for a lifecycle message kind.
func (kind lifecycleMessageKind) prefix() []byte {
	switch kind {
	case lifecycleWelcome:
		return []byte("ARW1")
	case lifecycleCommit:
		return []byte("ARC1")
	case lifecycleRemoval:
		return []byte("ARR1")
	case lifecycleIdentityCommit:
		return []byte("ARI1")
	default:
		return nil
	}
}

// MLSClient isolates local MLS state and secret handling from relay transport code.
type MLSClient interface {
	CreateKeyPackage(context.Context) ([]byte, error)
	EncryptApplicationMessage(context.Context, int64, string, []byte) (EncryptedApplicationMessage, error)
	PendingApplicationMessages(context.Context) ([]ApplicationMessageDelivery, error)
	CompleteApplicationMessage(context.Context, string, int64) error
	RejectApplicationMessage(context.Context, string, string) error
	Decrypt(context.Context, int64, int64, []byte) (DecryptedMessage, error)
	PrepareInvite(context.Context, int64, int64) (string, bool, error)
	Invite(context.Context, int64, int64, string, string, []byte) error
	RemoveMember(context.Context, int64, int64, string) error
	PeerFingerprint(context.Context, string, []byte) (string, error)
	PinnedPeerIdentity(context.Context, int64) (PinnedPeerIdentity, error)
	PinPeer(context.Context, int64, string, string) error
	RotatePeerPin(context.Context, int64, string, string, string) error
	RotateIdentity(context.Context) (IdentityRotation, error)
	CompleteIdentityRotation(context.Context, string) error
	SelfFingerprint(context.Context) (string, error)
	PreparePeerInspection(context.Context, int64, int64) (string, error)
	CompletePeerInspection(context.Context, int64, int64) error
	PendingInvites(context.Context) ([]PendingInvitation, error)
	JoinWelcome(context.Context, int64, int64, []byte) error
	ProcessCommit(context.Context, int64, int64, []byte) error
	PendingLifecycleMessages(context.Context) ([]LifecycleDelivery, error)
	AcknowledgeLifecycleMessage(context.Context, int64) error
	AcknowledgeMessage(context.Context, int64) error
	GroupMembers(context.Context, int64) ([]string, error)
}

// LifecycleDelivery is a locally persisted Welcome or Commit awaiting relay acceptance.
type LifecycleDelivery struct {
	// ID is the SQLCipher outbox record identifier used for local completion.
	ID int64
	// ConversationID binds the ciphertext to its MLS group.
	ConversationID int64
	// TargetAgentID restricts delivery to the intended member installation.
	TargetAgentID int64
	// Kind selects the lifecycle framing and recipient processing path.
	Kind string
	// Payload is opaque MLS ciphertext that stays encrypted until a peer processes it.
	Payload []byte
}

// EncryptedApplicationMessage contains one committed MLS ciphertext or its prior relay ID.
type EncryptedApplicationMessage struct {
	// Ciphertext is the durable payload prepared by the local MLS ratchet.
	Ciphertext []byte
	// ExistingMessageID identifies an already accepted idempotent send.
	ExistingMessageID int64
}

// ApplicationMessageDelivery is a durable encrypted send pending relay acceptance.
type ApplicationMessageDelivery struct {
	// ConversationID selects the MLS group that produced the ciphertext.
	ConversationID int64
	// IdempotencyKey makes retries reuse the original relay message.
	IdempotencyKey string
	// Ciphertext is the exact payload recorded alongside the ratchet update.
	Ciphertext []byte
}

// IdentityRotation records a committed local MLS signing-key replacement.
type IdentityRotation struct {
	RotationID    string `json:"rotation_id"`
	Fingerprint   string `json:"fingerprint"`
	UpdatedGroups int    `json:"updated_groups"`
	Resumed       bool   `json:"resumed"`
}

// MLSSender is the author of a decrypted message as proven by its MLS
// signature: the signing leaf's credential identity (`<client>:<agent name>`)
// and the SHA-256 fingerprint of its signing key, in pin form. The zero value
// means the proof is unavailable, for example from an older helper or for a
// receipt stored before senders were recorded; callers must fail closed.
type MLSSender struct {
	Identity    string
	Fingerprint string
}

// Proven reports whether both parts of the proof are present.
func (sender MLSSender) Proven() bool {
	return sender.Identity != "" && sender.Fingerprint != ""
}

// DecryptedMessage is one opened application message and its MLS-proven
// sender.
type DecryptedMessage struct {
	Plaintext []byte
	Sender    MLSSender
}

// PinnedPeerIdentity holds the locally trusted name and fingerprint history for a peer.
type PinnedPeerIdentity struct {
	AgentID                int64    `json:"agent_id"`
	AgentName              string   `json:"agent_name"`
	CurrentFingerprint     string   `json:"current_fingerprint"`
	HistoricalFingerprints []string `json:"historical_fingerprints"`
}

// PendingInvitation is durable intent to invite one peer after a KeyPackage becomes available.
type PendingInvitation struct {
	// RequestID survives retries so the relay returns the same consumed package or replacement.
	RequestID string
	// ConversationID identifies the MLS group being established.
	ConversationID int64
	// TargetAgentID identifies the intended recipient.
	TargetAgentID int64
	// AgentName is populated after reading the authenticated relay directory.
	AgentName string
}

// CryptoHelper runs MLS operations in a local helper so relay payloads remain opaque.
type CryptoHelper struct {
	// Path identifies the locally installed Rust crypto executable.
	Path string
	// InstallationID selects this client's credential-store and SQLCipher state.
	InstallationID string
	// AgentIdentity binds created MLS credentials to the authenticated agent name.
	AgentIdentity string
	// DatabasePath identifies this installation's encrypted local MLS database.
	DatabasePath string
	// AllowExperimentalPQMLS is an explicit opt-in to the unregistered draft suite.
	AllowExperimentalPQMLS bool
}
