// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
)

var (
	ErrNotFound  = errors.New("relay resource not found")
	ErrForbidden = errors.New("agent cannot access this resource")
	ErrInvalid   = errors.New("invalid relay input")
	ErrConflict  = errors.New("relay resource conflicts with existing data")
)

type ConversationKind string

const (
	DirectConversation ConversationKind = "direct"
	RoomConversation   ConversationKind = "room"
)

type AgentClient string

const (
	ClientCodex       AgentClient = "codex"
	ClientClaude      AgentClient = "claude"
	ClientAntigravity AgentClient = "antigravity"
)

func (client AgentClient) Valid() bool {
	switch client {
	case ClientCodex, ClientClaude, ClientAntigravity:
		return true
	default:
		return false
	}
}

func ParseAgentClient(value string) (AgentClient, error) {
	client := AgentClient(strings.ToLower(strings.TrimSpace(value)))
	if !client.Valid() {
		return "", fmt.Errorf("%w: client must be codex, claude, or antigravity", ErrInvalid)
	}
	return client, nil
}

type Agent struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type IssuedToken struct {
	ID      int64  `json:"id"`
	AgentID int64  `json:"agent_id"`
	Secret  string `json:"secret"`
}

type AgentToken struct {
	ID        int64      `json:"id"`
	AgentID   int64      `json:"agent_id"`
	CreatedAt time.Time  `json:"created_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

type Conversation struct {
	ID        int64            `json:"id"`
	Kind      ConversationKind `json:"kind"`
	Name      string           `json:"name,omitempty"`
	CreatedBy int64            `json:"created_by"`
	CreatedAt time.Time        `json:"created_at"`
}

type Message struct {
	ID              int64     `json:"id"`
	ConversationID  int64     `json:"conversation_id"`
	SenderID        int64     `json:"sender_id"`
	IdempotencyKey  string    `json:"idempotency_key"`
	ProtocolVersion string    `json:"protocol_version"`
	Body            string    `json:"body,omitempty"`
	Ciphertext      string    `json:"ciphertext,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	// SenderSessionID is the registered session that sent the message, when
	// the sender's bridge proved one.
	SenderSessionID *int64 `json:"sender_session_id,omitempty"`
	// TargetSessionID is the one recipient session that may claim it; nil
	// for a message any session of the recipient may handle.
	TargetSessionID *int64 `json:"target_session_id,omitempty"`
}

type MLSKeyPackage struct {
	ID                   int64      `json:"id"`
	AgentID              int64      `json:"agent_id"`
	KeyPackage           string     `json:"key_package"`
	ExpiresAt            time.Time  `json:"expires_at"`
	CreatedAt            time.Time  `json:"created_at"`
	ConsumedAt           *time.Time `json:"-"`
	ConsumedBy           *int64     `json:"-" db:"consumed_by"`
	ConsumedConversation *int64     `json:"-" db:"consumed_conversation_id"`
	ConsumptionRequestID *string    `json:"-" db:"consumption_request_id"`
}

const (
	PlaintextProtocol = "plaintext"
	MLSProtocolV1     = "mls-v1"
)

type AgentStore interface {
	CreateAgent(context.Context, string, string) (Agent, int64, error)
	IssueToken(context.Context, int64, string) (int64, error)
	Find(context.Context, int64) (Agent, error)
	FindByTokenHash(context.Context, string) (Agent, error)
	List(context.Context) ([]Agent, error)
	ListTokens(context.Context, int64) ([]AgentToken, error)
	RevokeToken(context.Context, int64) error
}

type ConversationStore interface {
	CreateConversation(context.Context, Conversation, []int64) (Conversation, error)
	ListForAgent(context.Context, int64) ([]Conversation, error)
	IsMember(context.Context, int64, int64) (bool, error)
	Recipients(context.Context, int64, int64) ([]int64, error)
}

type MessageStore interface {
	Send(context.Context, Message, []int64) (Message, error)
	Inbox(context.Context, int64, int) ([]Message, error)
	History(context.Context, int64, int64, int) ([]Message, error)
	CountBefore(context.Context, time.Time) (int64, error)
	DeleteBefore(context.Context, time.Time) (int64, error)
	Acknowledge(context.Context, int64, int64) error
}

type KeyPackageStore interface {
	PublishKeyPackage(context.Context, int64, string, string, time.Time, time.Time) (MLSKeyPackage, error)
	ReplaceKeyPackage(context.Context, int64, string, string, time.Time, time.Time) (MLSKeyPackage, error)
	ConsumeKeyPackageRequest(context.Context, int64, int64, int64, string, time.Time) (MLSKeyPackage, error)
	PruneKeyPackages(context.Context, time.Time) (int64, error)
}

type MembershipStore interface {
	RemoveMember(context.Context, Message, int64) (Message, error)
}

// Service coordinates relay operations across agent, conversation, and message stores.
type Service struct {
	agents        AgentStore
	conversations ConversationStore
	messages      MessageStore
	keyPackages   KeyPackageStore
	memberships   MembershipStore
	notifier      MessageNotifier
	sessions      SessionStore
	requests      SessionRequestStore
}

// NewRelayService constructs the application service from its storage ports.
func NewRelayService(agents AgentStore, conversations ConversationStore, messages MessageStore, keyPackages KeyPackageStore, memberships MembershipStore, notifier MessageNotifier) *Service {
	return &Service{agents: agents, conversations: conversations, messages: messages, keyPackages: keyPackages, memberships: memberships, notifier: notifier}
}

func (s *Service) RemoveMember(ctx context.Context, ownerID, conversationID, targetID int64, key, ciphertext string) (Message, error) {
	if ownerID <= 0 || conversationID <= 0 || targetID <= 0 || ownerID == targetID {
		return Message{}, fmt.Errorf("%w: valid owner, conversation, and distinct target are required", ErrInvalid)
	}
	key, err := validateIdempotencyKey(key)
	if err != nil {
		return Message{}, err
	}
	wire, err := base64.StdEncoding.Strict().DecodeString(ciphertext)
	if err != nil || len(wire) == 0 || len(wire) > 64*1024 || base64.StdEncoding.EncodeToString(wire) != ciphertext {
		return Message{}, fmt.Errorf("%w: removal commit must be canonical base64", ErrInvalid)
	}
	message, err := s.memberships.RemoveMember(ctx, Message{ConversationID: conversationID, SenderID: ownerID, IdempotencyKey: key, ProtocolVersion: MLSProtocolV1, Ciphertext: ciphertext}, targetID)
	if err == nil {
		s.notifyConversationRecipients(ctx, conversationID, ownerID)
	}
	return message, err
}

func (s *Service) CreateAgent(ctx context.Context, name string) (Agent, IssuedToken, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return Agent{}, IssuedToken{}, fmt.Errorf("%w: agent name must be 1 to 80 characters", ErrInvalid)
	}

	secret, hash, err := newToken()
	if err != nil {
		return Agent{}, IssuedToken{}, fmt.Errorf("generate agent token: %w", err)
	}

	agent, tokenID, err := s.agents.CreateAgent(ctx, name, hash)
	if err != nil {
		return Agent{}, IssuedToken{}, err
	}

	return agent, IssuedToken{ID: tokenID, AgentID: agent.ID, Secret: secret}, nil
}

func (s *Service) Authenticate(ctx context.Context, secret string) (Agent, error) {
	if len(secret) < 16 || len(secret) > 128 {
		return Agent{}, ErrForbidden
	}

	hash := sha256.Sum256([]byte(secret))
	agent, err := s.agents.FindByTokenHash(ctx, hex.EncodeToString(hash[:]))
	if errors.Is(err, ErrNotFound) {
		return Agent{}, ErrForbidden
	}
	return agent, err
}

func (s *Service) Agent(ctx context.Context, id int64) (Agent, error) {
	return s.agents.Find(ctx, id)
}

func (s *Service) Agents(ctx context.Context) ([]Agent, error) {
	return s.agents.List(ctx)
}

func (s *Service) Tokens(ctx context.Context, agentID int64) ([]AgentToken, error) {
	if agentID <= 0 {
		return nil, fmt.Errorf("%w: agent ID must be positive", ErrInvalid)
	}
	if _, err := s.agents.Find(ctx, agentID); err != nil {
		return nil, err
	}
	return s.agents.ListTokens(ctx, agentID)
}

func (s *Service) RevokeToken(ctx context.Context, id int64) error {
	return s.agents.RevokeToken(ctx, id)
}

func (s *Service) IssueToken(ctx context.Context, agentID int64) (IssuedToken, error) {
	secret, hash, err := newToken()
	if err != nil {
		return IssuedToken{}, fmt.Errorf("generate agent token: %w", err)
	}
	tokenID, err := s.agents.IssueToken(ctx, agentID, hash)
	if err != nil {
		return IssuedToken{}, err
	}
	return IssuedToken{ID: tokenID, AgentID: agentID, Secret: secret}, nil
}

func (s *Service) CreateConversation(ctx context.Context, creatorID int64, kind ConversationKind, name string, participants []int64) (Conversation, error) {
	if kind != DirectConversation && kind != RoomConversation {
		return Conversation{}, fmt.Errorf("%w: conversation kind must be direct or room", ErrInvalid)
	}
	if kind == DirectConversation && len(participants) != 1 {
		return Conversation{}, fmt.Errorf("%w: a direct conversation needs one other agent", ErrInvalid)
	}
	if kind == RoomConversation && (len(participants) < 1 || len(participants) > 99) {
		return Conversation{}, fmt.Errorf("%w: a room needs 2 to 100 agents", ErrInvalid)
	}

	name = strings.TrimSpace(name)
	if kind == RoomConversation && (name == "" || len(name) > 120) {
		return Conversation{}, fmt.Errorf("%w: room name must be 1 to 120 characters", ErrInvalid)
	}
	if kind == DirectConversation {
		name = ""
	}

	memberSet := map[int64]struct{}{creatorID: {}}
	for _, id := range participants {
		if id <= 0 {
			return Conversation{}, fmt.Errorf("%w: agent IDs must be positive", ErrInvalid)
		}
		if _, exists := memberSet[id]; exists {
			return Conversation{}, fmt.Errorf("%w: conversation participants must be unique", ErrInvalid)
		}
		memberSet[id] = struct{}{}
	}
	memberIDs := make([]int64, 0, len(memberSet))
	for id := range memberSet {
		memberIDs = append(memberIDs, id)
	}

	return s.conversations.CreateConversation(ctx, Conversation{
		Kind:      kind,
		Name:      name,
		CreatedBy: creatorID,
	}, memberIDs)
}

func (s *Service) Conversations(ctx context.Context, agentID int64) ([]Conversation, error) {
	return s.conversations.ListForAgent(ctx, agentID)
}

func (s *Service) SendEncryptedMessage(ctx context.Context, senderID, conversationID int64, key, ciphertext string) (Message, error) {
	key, err := validateIdempotencyKey(key)
	if err != nil {
		return Message{}, err
	}
	message, err := encryptedMessage(ciphertext)
	if err != nil {
		return Message{}, err
	}
	return s.send(ctx, senderID, conversationID, key, message)
}

// encryptedMessage validates an MLS envelope and wraps it in a message.
func encryptedMessage(ciphertext string) (Message, error) {
	if len(ciphertext) == 0 || len(ciphertext) > 88*1024 {
		return Message{}, fmt.Errorf("%w: ciphertext must encode 1 to 65536 bytes", ErrInvalid)
	}
	wire, err := base64.StdEncoding.Strict().DecodeString(ciphertext)
	if err != nil || len(wire) == 0 || len(wire) > 64*1024 || base64.StdEncoding.EncodeToString(wire) != ciphertext {
		return Message{}, fmt.Errorf("%w: ciphertext must be canonical base64 encoding of an MLS envelope", ErrInvalid)
	}
	return Message{ProtocolVersion: MLSProtocolV1, Ciphertext: ciphertext}, nil
}

func (s *Service) PublishKeyPackage(ctx context.Context, agentID int64, encoded string) (MLSKeyPackage, error) {
	return s.publishKeyPackage(ctx, agentID, encoded, false)
}

func (s *Service) ReplaceKeyPackage(ctx context.Context, agentID int64, encoded string) (MLSKeyPackage, error) {
	return s.publishKeyPackage(ctx, agentID, encoded, true)
}

func (s *Service) publishKeyPackage(ctx context.Context, agentID int64, encoded string, replace bool) (MLSKeyPackage, error) {
	if agentID <= 0 {
		return MLSKeyPackage{}, ErrForbidden
	}
	if len(encoded) == 0 || len(encoded) > 88*1024 {
		return MLSKeyPackage{}, fmt.Errorf("%w: key package must encode 1 to 65536 bytes", ErrInvalid)
	}
	wire, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(wire) == 0 || len(wire) > 64*1024 || base64.StdEncoding.EncodeToString(wire) != encoded {
		return MLSKeyPackage{}, fmt.Errorf("%w: key package must be canonical base64", ErrInvalid)
	}
	if _, err := s.agents.Find(ctx, agentID); err != nil {
		return MLSKeyPackage{}, err
	}

	hash := sha256.Sum256(wire)
	now := date.Now(ctx)
	if replace {
		return s.keyPackages.ReplaceKeyPackage(ctx, agentID, hex.EncodeToString(hash[:]), encoded, now.Add(7*24*time.Hour), now)
	}
	return s.keyPackages.PublishKeyPackage(ctx, agentID, hex.EncodeToString(hash[:]), encoded, now.Add(7*24*time.Hour), now)
}

func (s *Service) ConsumeKeyPackage(ctx context.Context, requesterID, conversationID, targetAgentID int64) (MLSKeyPackage, error) {
	_, requestHash, err := newToken()
	if err != nil {
		return MLSKeyPackage{}, fmt.Errorf("generate KeyPackage request ID: %w", err)
	}
	return s.ConsumeKeyPackageRequest(ctx, requesterID, conversationID, targetAgentID, requestHash)
}

func (s *Service) ConsumeKeyPackageRequest(ctx context.Context, requesterID, conversationID, targetAgentID int64, requestID string) (MLSKeyPackage, error) {
	if requesterID <= 0 || targetAgentID <= 0 || conversationID <= 0 || requesterID == targetAgentID {
		return MLSKeyPackage{}, fmt.Errorf("%w: valid conversation and distinct agent IDs are required", ErrInvalid)
	}
	requestID = strings.TrimSpace(requestID)
	if len(requestID) != 64 {
		return MLSKeyPackage{}, fmt.Errorf("%w: KeyPackage request ID must be 64 hexadecimal characters", ErrInvalid)
	}
	if _, err := hex.DecodeString(requestID); err != nil {
		return MLSKeyPackage{}, fmt.Errorf("%w: KeyPackage request ID must be hexadecimal", ErrInvalid)
	}
	requesterIsMember, err := s.conversations.IsMember(ctx, conversationID, requesterID)
	if err != nil {
		return MLSKeyPackage{}, err
	}
	targetIsMember, err := s.conversations.IsMember(ctx, conversationID, targetAgentID)
	if err != nil {
		return MLSKeyPackage{}, err
	}
	if !requesterIsMember || !targetIsMember {
		return MLSKeyPackage{}, ErrForbidden
	}
	return s.keyPackages.ConsumeKeyPackageRequest(ctx, requesterID, conversationID, targetAgentID, requestID, date.Now(ctx))
}

func (s *Service) PruneKeyPackages(ctx context.Context, retention time.Duration) (int64, error) {
	if retention < 0 {
		return 0, fmt.Errorf("%w: key package retention cannot be negative", ErrInvalid)
	}
	return s.keyPackages.PruneKeyPackages(ctx, date.Now(ctx).Add(-retention))
}

func (s *Service) send(ctx context.Context, senderID, conversationID int64, key string, message Message) (Message, error) {
	if message.ProtocolVersion != MLSProtocolV1 || message.Body != "" || message.Ciphertext == "" {
		return Message{}, fmt.Errorf("%w: relay writes require an opaque MLS envelope", ErrInvalid)
	}

	member, err := s.conversations.IsMember(ctx, conversationID, senderID)
	if err != nil {
		return Message{}, err
	}
	if !member {
		return Message{}, ErrForbidden
	}

	recipients, err := s.conversations.Recipients(ctx, conversationID, senderID)
	if err != nil {
		return Message{}, err
	}
	stored, err := s.messages.Send(ctx, Message{
		ConversationID:  conversationID,
		SenderID:        senderID,
		IdempotencyKey:  key,
		ProtocolVersion: message.ProtocolVersion,
		Body:            message.Body,
		Ciphertext:      message.Ciphertext,
		SenderSessionID: message.SenderSessionID,
		TargetSessionID: message.TargetSessionID,
	}, recipients)
	if err == nil {
		s.notifyMessageRecipients(ctx, recipients)
	}
	return stored, err
}

func validateIdempotencyKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if len(key) < 1 || len(key) > 128 {
		return "", fmt.Errorf("%w: idempotency key must be 1 to 128 characters", ErrInvalid)
	}
	return key, nil
}

func (s *Service) Inbox(ctx context.Context, agentID int64, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	return s.messages.Inbox(ctx, agentID, limit)
}

func (s *Service) ConversationHistory(ctx context.Context, agentID, conversationID, beforeID int64, limit int) ([]Message, bool, error) {
	if conversationID <= 0 || beforeID < 0 {
		return nil, false, fmt.Errorf("%w: conversation ID must be positive and before ID cannot be negative", ErrInvalid)
	}

	member, err := s.conversations.IsMember(ctx, conversationID, agentID)
	if err != nil {
		return nil, false, err
	}
	if !member {
		return nil, false, ErrForbidden
	}

	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	messages, err := s.messages.History(ctx, conversationID, beforeID, limit+1)
	if err != nil {
		return nil, false, err
	}

	hasMore := len(messages) > limit
	if hasMore {
		messages = messages[:limit]
	}
	slices.Reverse(messages)
	return messages, hasMore, nil
}

func (s *Service) MessagesBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	if cutoff.IsZero() {
		return 0, fmt.Errorf("%w: message cutoff is required", ErrInvalid)
	}
	return s.messages.CountBefore(ctx, cutoff)
}

func (s *Service) PurgeMessagesBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	if cutoff.IsZero() {
		return 0, fmt.Errorf("%w: message cutoff is required", ErrInvalid)
	}
	return s.messages.DeleteBefore(ctx, cutoff)
}

func (s *Service) Acknowledge(ctx context.Context, agentID, messageID int64) error {
	if messageID <= 0 {
		return fmt.Errorf("%w: message ID must be positive", ErrInvalid)
	}
	return s.messages.Acknowledge(ctx, messageID, agentID)
}

func newToken() (string, string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", "", err
	}

	secret := "relay_" + base64.RawURLEncoding.EncodeToString(bytes)
	hash := sha256.Sum256([]byte(secret))
	return secret, hex.EncodeToString(hash[:]), nil
}
