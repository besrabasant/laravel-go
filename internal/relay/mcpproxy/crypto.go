package mcpproxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type lifecycleMessageKind uint8

const (
	lifecycleWelcome lifecycleMessageKind = iota + 1
	lifecycleCommit
	lifecycleRemoval
	lifecycleIdentityCommit
)

const (
	keyPackageRefreshInterval      = 24 * time.Hour
	keyPackageRefreshRetryInterval = 5 * time.Minute
	keyPackageRefreshTimeout       = 15 * time.Second
)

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

type MLSClient interface {
	CreateKeyPackage(context.Context) ([]byte, error)
	EncryptApplicationMessage(context.Context, int64, string, []byte) (EncryptedApplicationMessage, error)
	PendingApplicationMessages(context.Context) ([]ApplicationMessageDelivery, error)
	CompleteApplicationMessage(context.Context, string, int64) error
	Decrypt(context.Context, int64, int64, []byte) ([]byte, error)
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
}

type LifecycleDelivery struct {
	ID             int64
	ConversationID int64
	TargetAgentID  int64
	Kind           string
	Payload        []byte
}

type EncryptedApplicationMessage struct {
	Ciphertext        []byte
	ExistingMessageID int64
}

type ApplicationMessageDelivery struct {
	ConversationID int64
	IdempotencyKey string
	Ciphertext     []byte
}

type IdentityRotation struct {
	RotationID    string `json:"rotation_id"`
	Fingerprint   string `json:"fingerprint"`
	UpdatedGroups int    `json:"updated_groups"`
	Resumed       bool   `json:"resumed"`
}

type PinnedPeerIdentity struct {
	AgentID                int64    `json:"agent_id"`
	AgentName              string   `json:"agent_name"`
	CurrentFingerprint     string   `json:"current_fingerprint"`
	HistoricalFingerprints []string `json:"historical_fingerprints"`
}

type PendingInvitation struct {
	RequestID      string
	ConversationID int64
	TargetAgentID  int64
	AgentName      string
}

type CryptoHelper struct {
	Path           string
	InstallationID string
	AgentIdentity  string
	DatabasePath   string
}

func (helper CryptoHelper) CreateKeyPackage(ctx context.Context) ([]byte, error) {
	output, err := helper.runRaw(ctx, []string{"key-package-existing", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath}, nil)
	if err != nil {
		return nil, err
	}
	var result struct {
		KeyPackageHex string `json:"key_package_hex"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, fmt.Errorf("decode local MLS KeyPackage: %w", err)
	}
	keyPackage, err := hex.DecodeString(result.KeyPackageHex)
	if err != nil || len(keyPackage) == 0 {
		return nil, errors.New("local MLS helper returned an invalid KeyPackage")
	}
	return keyPackage, nil
}

func (helper CryptoHelper) Encrypt(ctx context.Context, conversationID int64, plaintext []byte) ([]byte, error) {
	return helper.run(ctx, []string{"encrypt-stdin", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath, strconv.FormatInt(conversationID, 10)}, plaintext)
}

func (helper CryptoHelper) EncryptApplicationMessage(ctx context.Context, conversationID int64, idempotencyKey string, plaintext []byte) (EncryptedApplicationMessage, error) {
	output, err := helper.runRaw(ctx, []string{"encrypt-application-message-stdin", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath, strconv.FormatInt(conversationID, 10), idempotencyKey}, plaintext)
	if err != nil {
		return EncryptedApplicationMessage{}, err
	}
	var result struct {
		CiphertextHex     string `json:"ciphertext_hex"`
		ExistingMessageID int64  `json:"existing_message_id"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return EncryptedApplicationMessage{}, errors.New("local MLS helper returned an invalid application message")
	}
	ciphertext, err := hex.DecodeString(result.CiphertextHex)
	if err != nil || (result.ExistingMessageID <= 0 && len(ciphertext) == 0) || (result.ExistingMessageID > 0 && len(ciphertext) != 0) {
		return EncryptedApplicationMessage{}, errors.New("local MLS helper returned an invalid application outbox result")
	}
	return EncryptedApplicationMessage{Ciphertext: ciphertext, ExistingMessageID: result.ExistingMessageID}, nil
}

func (helper CryptoHelper) PendingApplicationMessages(ctx context.Context) ([]ApplicationMessageDelivery, error) {
	output, err := helper.runRaw(ctx, []string{"application-outbox-list", helper.InstallationID, helper.DatabasePath}, nil)
	if err != nil {
		return nil, err
	}
	var pending []struct {
		ConversationID int64  `json:"conversation_id"`
		IdempotencyKey string `json:"idempotency_key"`
		CiphertextHex  string `json:"ciphertext_hex"`
	}
	if err := json.Unmarshal(output, &pending); err != nil {
		return nil, errors.New("local MLS helper returned an invalid application outbox")
	}
	deliveries := make([]ApplicationMessageDelivery, 0, len(pending))
	for _, item := range pending {
		ciphertext, err := hex.DecodeString(item.CiphertextHex)
		if err != nil || item.ConversationID <= 0 || strings.TrimSpace(item.IdempotencyKey) == "" || len(ciphertext) == 0 {
			return nil, errors.New("local MLS helper returned an invalid pending application message")
		}
		deliveries = append(deliveries, ApplicationMessageDelivery{ConversationID: item.ConversationID, IdempotencyKey: item.IdempotencyKey, Ciphertext: ciphertext})
	}
	return deliveries, nil
}

func (helper CryptoHelper) CompleteApplicationMessage(ctx context.Context, idempotencyKey string, messageID int64) error {
	_, err := helper.runRaw(ctx, []string{"application-outbox-complete", helper.InstallationID, helper.DatabasePath, idempotencyKey, strconv.FormatInt(messageID, 10)}, nil)
	return err
}

func (helper CryptoHelper) CacheSentMessage(ctx context.Context, conversationID, messageID int64, ciphertext, plaintext []byte) error {
	input, err := json.Marshal(map[string]string{
		"ciphertext_hex": hex.EncodeToString(ciphertext),
		"plaintext_hex":  hex.EncodeToString(plaintext),
	})
	if err != nil {
		return fmt.Errorf("encode local sent-message history: %w", err)
	}
	_, err = helper.runRaw(ctx, []string{"message-sent-cache", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(messageID, 10)}, input)
	return err
}

func (helper CryptoHelper) Decrypt(ctx context.Context, conversationID, messageID int64, ciphertext []byte) ([]byte, error) {
	return helper.run(ctx, []string{"decrypt-message-stdin", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(messageID, 10)}, ciphertext)
}

func (helper CryptoHelper) PrepareInvite(ctx context.Context, conversationID, targetAgentID int64) (string, bool, error) {
	arguments := []string{"invite-prepare", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(targetAgentID, 10)}
	output, err := helper.runRaw(ctx, arguments, nil)
	if err != nil {
		return "", false, err
	}
	var operation struct {
		RequestID string `json:"request_id"`
		Completed bool   `json:"completed"`
	}
	if err := json.Unmarshal(output, &operation); err != nil || len(operation.RequestID) != 64 {
		return "", false, errors.New("local MLS helper returned an invalid invitation operation")
	}
	if _, err := hex.DecodeString(operation.RequestID); err != nil {
		return "", false, errors.New("local MLS helper returned an invalid invitation request ID")
	}
	return operation.RequestID, operation.Completed, nil
}

func (helper CryptoHelper) Invite(ctx context.Context, conversationID, targetAgentID int64, requestID, expectedAgentName string, keyPackage []byte) error {
	arguments := []string{"invite-stdin", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(targetAgentID, 10), requestID, expectedAgentName}
	output, err := helper.runRaw(ctx, arguments, keyPackage)
	if err != nil {
		return err
	}
	var result struct {
		Queued    bool `json:"queued"`
		Completed bool `json:"completed"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return fmt.Errorf("decode local MLS invitation result: %w", err)
	}
	if !result.Queued && !result.Completed {
		return errors.New("local MLS helper did not queue the invitation")
	}
	return nil
}

func (helper CryptoHelper) RemoveMember(ctx context.Context, conversationID, targetAgentID int64, expectedAgentName string) error {
	arguments := []string{"remove-member-prepare", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(targetAgentID, 10), expectedAgentName}
	_, err := helper.runRaw(ctx, arguments, nil)
	return err
}

func (helper CryptoHelper) PeerFingerprint(ctx context.Context, expectedAgentName string, keyPackage []byte) (string, error) {
	output, err := helper.runRaw(ctx, []string{"peer-fingerprint", helper.InstallationID, helper.DatabasePath, expectedAgentName}, keyPackage)
	if err != nil {
		return "", err
	}
	var result struct {
		Fingerprint string `json:"fingerprint"`
	}
	if err := json.Unmarshal(output, &result); err != nil || len(result.Fingerprint) != 64 {
		return "", errors.New("local MLS helper returned an invalid peer fingerprint")
	}
	if _, err := hex.DecodeString(result.Fingerprint); err != nil {
		return "", errors.New("local MLS helper returned a non-hex peer fingerprint")
	}
	return result.Fingerprint, nil
}

func (helper CryptoHelper) PinPeer(ctx context.Context, agentID int64, agentName, fingerprint string) error {
	_, err := helper.runRaw(ctx, []string{"peer-pin", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(agentID, 10), agentName, fingerprint}, nil)
	return err
}

func (helper CryptoHelper) PinnedPeerIdentity(ctx context.Context, agentID int64) (PinnedPeerIdentity, error) {
	output, err := helper.runRaw(ctx, []string{"peer-pin-get", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(agentID, 10)}, nil)
	if err != nil {
		return PinnedPeerIdentity{}, err
	}
	var pin PinnedPeerIdentity
	if err := json.Unmarshal(output, &pin); err != nil || pin.AgentID != agentID || strings.TrimSpace(pin.AgentName) == "" {
		return PinnedPeerIdentity{}, errors.New("local MLS helper returned an invalid peer pin")
	}
	if err := validateFingerprint(pin.CurrentFingerprint); err != nil {
		return PinnedPeerIdentity{}, errors.New("local MLS helper returned an invalid current peer fingerprint")
	}
	for _, fingerprint := range pin.HistoricalFingerprints {
		if err := validateFingerprint(fingerprint); err != nil {
			return PinnedPeerIdentity{}, errors.New("local MLS helper returned an invalid historical peer fingerprint")
		}
	}
	return pin, nil
}

func validateFingerprint(fingerprint string) error {
	decoded, err := hex.DecodeString(fingerprint)
	if err != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != fingerprint {
		return errors.New("invalid SHA-256 fingerprint")
	}
	return nil
}

func (helper CryptoHelper) RotatePeerPin(ctx context.Context, agentID int64, agentName, oldFingerprint, newFingerprint string) error {
	_, err := helper.runRaw(ctx, []string{"peer-pin-rotate", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(agentID, 10), agentName, oldFingerprint, newFingerprint}, nil)
	return err
}

func (helper CryptoHelper) SelfFingerprint(ctx context.Context) (string, error) {
	output, err := helper.runRaw(ctx, []string{"self-fingerprint", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath}, nil)
	if err != nil {
		return "", err
	}
	var result struct {
		Fingerprint string `json:"fingerprint"`
	}
	if err := json.Unmarshal(output, &result); err != nil || len(result.Fingerprint) != 64 {
		return "", errors.New("local MLS helper returned an invalid identity fingerprint")
	}
	return result.Fingerprint, nil
}

func (helper CryptoHelper) RotateIdentity(ctx context.Context) (IdentityRotation, error) {
	output, err := helper.runRaw(ctx, []string{"identity-rotate", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath}, nil)
	if err != nil {
		return IdentityRotation{}, err
	}
	var rotation IdentityRotation
	if err := json.Unmarshal(output, &rotation); err != nil || len(rotation.RotationID) != 48 || len(rotation.Fingerprint) != 64 {
		return IdentityRotation{}, errors.New("local MLS helper returned an invalid identity rotation")
	}
	if _, err := hex.DecodeString(rotation.Fingerprint); err != nil {
		return IdentityRotation{}, errors.New("local MLS helper returned a non-hex identity fingerprint")
	}
	return rotation, nil
}

func (helper CryptoHelper) CompleteIdentityRotation(ctx context.Context, rotationID string) error {
	_, err := helper.runRaw(ctx, []string{"identity-rotation-complete", helper.InstallationID, helper.DatabasePath, rotationID}, nil)
	return err
}

func (helper CryptoHelper) PreparePeerInspection(ctx context.Context, conversationID, targetAgentID int64) (string, error) {
	output, err := helper.runRaw(ctx, []string{"peer-inspect-prepare", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(targetAgentID, 10)}, nil)
	if err != nil {
		return "", err
	}
	var result struct {
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal(output, &result); err != nil || len(result.RequestID) != 64 {
		return "", errors.New("local MLS helper returned invalid peer inspection operation")
	}
	return result.RequestID, nil
}

func (helper CryptoHelper) CompletePeerInspection(ctx context.Context, conversationID, targetAgentID int64) error {
	_, err := helper.runRaw(ctx, []string{"peer-inspect-complete", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(targetAgentID, 10)}, nil)
	return err
}

func (helper CryptoHelper) PendingInvites(ctx context.Context) ([]PendingInvitation, error) {
	output, err := helper.runRaw(ctx, []string{"invite-list", helper.InstallationID, helper.DatabasePath}, nil)
	if err != nil {
		return nil, err
	}
	var pending []struct {
		RequestID      string `json:"request_id"`
		ConversationID int64  `json:"conversation_id"`
		TargetAgentID  int64  `json:"target_agent_id"`
	}
	if err := json.Unmarshal(output, &pending); err != nil {
		return nil, fmt.Errorf("decode pending MLS invitations: %w", err)
	}
	result := make([]PendingInvitation, 0, len(pending))
	for _, item := range pending {
		if item.ConversationID <= 0 || item.TargetAgentID <= 0 || len(item.RequestID) != 64 {
			return nil, errors.New("local MLS helper returned an invalid pending invitation")
		}
		if _, err := hex.DecodeString(item.RequestID); err != nil {
			return nil, errors.New("local MLS helper returned an invalid invitation request ID")
		}
		result = append(result, PendingInvitation{RequestID: item.RequestID, ConversationID: item.ConversationID, TargetAgentID: item.TargetAgentID})
	}
	return result, nil
}

func (helper CryptoHelper) JoinWelcome(ctx context.Context, conversationID, messageID int64, welcome []byte) error {
	arguments := []string{"join-welcome-stdin", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(messageID, 10)}
	_, err := helper.runRaw(ctx, arguments, welcome)
	return err
}

func (helper CryptoHelper) ProcessCommit(ctx context.Context, conversationID, messageID int64, commit []byte) error {
	arguments := []string{"process-commit-stdin", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(messageID, 10)}
	_, err := helper.runRaw(ctx, arguments, commit)
	return err
}

func (helper CryptoHelper) AcknowledgeMessage(ctx context.Context, messageID int64) error {
	if messageID <= 0 {
		return errors.New("message ID must be positive")
	}
	_, err := helper.runRaw(ctx, []string{"message-ack", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(messageID, 10)}, nil)
	return err
}

func (helper CryptoHelper) PendingLifecycleMessages(ctx context.Context) ([]LifecycleDelivery, error) {
	output, err := helper.runRaw(ctx, []string{"outbox-list", helper.InstallationID, helper.DatabasePath}, nil)
	if err != nil {
		return nil, err
	}
	var pending []struct {
		ID             int64  `json:"id"`
		ConversationID int64  `json:"conversation_id"`
		TargetAgentID  int64  `json:"target_agent_id"`
		Kind           string `json:"kind"`
		PayloadHex     string `json:"payload_hex"`
	}
	if err := json.Unmarshal(output, &pending); err != nil {
		return nil, fmt.Errorf("decode MLS lifecycle outbox: %w", err)
	}
	deliveries := make([]LifecycleDelivery, 0, len(pending))
	for _, item := range pending {
		payload, err := hex.DecodeString(item.PayloadHex)
		if err != nil || item.ID <= 0 || item.ConversationID <= 0 || item.TargetAgentID <= 0 || len(payload) == 0 {
			return nil, errors.New("local MLS helper returned an invalid lifecycle outbox entry")
		}
		deliveries = append(deliveries, LifecycleDelivery{
			ID: item.ID, ConversationID: item.ConversationID, TargetAgentID: item.TargetAgentID,
			Kind: item.Kind, Payload: payload,
		})
	}
	return deliveries, nil
}

func (helper CryptoHelper) AcknowledgeLifecycleMessage(ctx context.Context, id int64) error {
	if id <= 0 {
		return errors.New("lifecycle outbox ID must be positive")
	}
	_, err := helper.runRaw(ctx, []string{"outbox-ack", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(id, 10)}, nil)
	return err
}

func (helper CryptoHelper) run(ctx context.Context, arguments []string, input []byte) ([]byte, error) {
	output, err := helper.runRaw(ctx, arguments, input)
	if err != nil {
		return nil, err
	}
	var result struct {
		ValueHex string `json:"value_hex"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, fmt.Errorf("decode local MLS operation result: %w", err)
	}
	value, err := hex.DecodeString(result.ValueHex)
	if err != nil || len(value) == 0 {
		return nil, errors.New("local MLS helper returned invalid data")
	}
	return value, nil
}

func (helper CryptoHelper) runRaw(ctx context.Context, arguments []string, input []byte) ([]byte, error) {
	if helper.Path == "" || helper.InstallationID == "" || helper.DatabasePath == "" {
		return nil, errors.New("MLS helper configuration is incomplete")
	}
	command := exec.CommandContext(ctx, helper.Path, arguments...)
	command.Stdin = bytes.NewReader(input)
	output, err := command.Output()
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) && len(exitError.Stderr) > 0 {
			return nil, localMLSFailure(err, string(exitError.Stderr), helper)
		}
		return nil, fmt.Errorf("local MLS operation failed: %w", err)
	}
	return output, nil
}

func localMLSFailure(err error, stderr string, helper CryptoHelper) error {
	stderr = strings.TrimSpace(stderr)
	stderr = strings.ReplaceAll(stderr, helper.DatabasePath, "<MLS database>")
	stderr = strings.ReplaceAll(stderr, helper.InstallationID, "<installation>")
	if stderr == "" {
		return fmt.Errorf("local MLS operation failed: %w", err)
	}
	return fmt.Errorf("local MLS operation failed: %w: %s", err, stderr)
}

type encryptedSendInput struct {
	ConversationID int64  `json:"conversation_id"`
	IdempotencyKey string `json:"idempotency_key"`
	Body           string `json:"body"`
}

func sendEncryptedMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	encoded, err := json.Marshal(request.Params.Arguments)
	if err != nil {
		return nil, fmt.Errorf("encode message request: %w", err)
	}
	var input encryptedSendInput
	if err := json.Unmarshal(encoded, &input); err != nil {
		return nil, fmt.Errorf("decode message request: %w", err)
	}
	if input.ConversationID <= 0 || strings.TrimSpace(input.IdempotencyKey) == "" || input.Body == "" {
		return nil, errors.New("conversation_id, idempotency_key, and body are required")
	}
	if err := flushApplicationOutbox(ctx, remote, crypto); err != nil {
		return nil, fmt.Errorf("deliver pending encrypted messages before sending: %w", err)
	}
	message, err := crypto.EncryptApplicationMessage(ctx, input.ConversationID, input.IdempotencyKey, []byte(input.Body))
	if err != nil {
		return nil, fmt.Errorf("encrypt message locally: %w", err)
	}
	if message.ExistingMessageID > 0 {
		return &mcp.CallToolResult{StructuredContent: map[string]any{"id": message.ExistingMessageID, "sent": true, "replayed": true}}, nil
	}
	result, err := deliverApplicationMessage(ctx, remote, crypto, ApplicationMessageDelivery{
		ConversationID: input.ConversationID,
		IdempotencyKey: input.IdempotencyKey,
		Ciphertext:     message.Ciphertext,
	})
	return result, err
}

func flushApplicationOutbox(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) error {
	pending, err := crypto.PendingApplicationMessages(ctx)
	if err != nil {
		return fmt.Errorf("read encrypted message outbox: %w", err)
	}
	for _, message := range pending {
		if _, err := deliverApplicationMessage(ctx, remote, crypto, message); err != nil {
			return err
		}
	}
	return nil
}

func deliverApplicationMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, message ApplicationMessageDelivery) (*mcp.CallToolResult, error) {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{
		Name: "send_encrypted_message",
		Arguments: map[string]any{
			"conversation_id": message.ConversationID,
			"idempotency_key": message.IdempotencyKey,
			"ciphertext":      base64.StdEncoding.EncodeToString(message.Ciphertext),
		},
	})
	if err != nil {
		return result, err
	}
	if result == nil {
		return nil, errors.New("relay returned an empty encrypted-message response")
	}
	if result.IsError {
		return result, errors.New("relay rejected encrypted-message delivery; it remains in the local outbox")
	}
	messageID, ok := relayMessageID(result)
	if !ok {
		return addHistoryCacheWarning(result), errors.New("relay accepted message without a valid message ID; it remains in the local outbox")
	}
	if err := crypto.CompleteApplicationMessage(ctx, message.IdempotencyKey, messageID); err != nil {
		return addHistoryCacheWarning(result), fmt.Errorf("record accepted encrypted message locally: %w", err)
	}
	return result, nil
}

func relayMessageID(result *mcp.CallToolResult) (int64, bool) {
	if result == nil || result.StructuredContent == nil {
		return 0, false
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return 0, false
	}
	var output map[string]any
	if err := json.Unmarshal(encoded, &output); err != nil {
		return 0, false
	}
	messageID, ok := jsonInteger(output["id"])
	return messageID, ok && messageID > 0
}

func addHistoryCacheWarning(result *mcp.CallToolResult) *mcp.CallToolResult {
	result.Content = append(result.Content, &mcp.TextContent{
		Text: "The relay accepted this message, but this installation could not cache its sent history. Do not resend it; older sent history may be unavailable here.",
	})
	return result
}

func removeSecureMember(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var input struct {
		ConversationID int64 `json:"conversation_id"`
		AgentID        int64 `json:"agent_id"`
	}
	encoded, err := json.Marshal(request.Params.Arguments)
	if err != nil || json.Unmarshal(encoded, &input) != nil || input.ConversationID <= 0 || input.AgentID <= 0 {
		return nil, errors.New("valid conversation_id and agent_id are required")
	}
	pending, err := crypto.PendingLifecycleMessages(ctx)
	if err != nil {
		return nil, fmt.Errorf("read pending MLS lifecycle changes: %w", err)
	}
	if containsPendingRemoval(pending, input.ConversationID, input.AgentID) {
		if err := deliverPendingLifecycleMessages(ctx, remote, crypto); err != nil {
			return nil, fmt.Errorf("retry durable MLS member removal: %w", err)
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Member removal was already committed locally and has now been durably accepted by the relay."}}}, nil
	}
	if len(pending) > 0 {
		if err := deliverPendingLifecycleMessages(ctx, remote, crypto); err != nil {
			return nil, fmt.Errorf("deliver earlier MLS group changes before removal: %w", err)
		}
	}
	names, err := relayAgentNames(ctx, remote)
	if err != nil {
		return nil, fmt.Errorf("identify MLS removal target: %w", err)
	}
	name, ok := names[input.AgentID]
	if !ok {
		return nil, errors.New("removal target is missing from the authenticated agent directory")
	}
	if err := crypto.RemoveMember(ctx, input.ConversationID, input.AgentID, name); err != nil {
		return nil, fmt.Errorf("create local MLS removal Commit: %w", err)
	}
	if err := deliverPendingLifecycleMessages(ctx, remote, crypto); err != nil {
		return nil, fmt.Errorf("deliver durable MLS membership change: %w", err)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Member removed after the MLS Commit was durably accepted by the relay."}}}, nil
}

func containsPendingRemoval(deliveries []LifecycleDelivery, conversationID, targetAgentID int64) bool {
	for _, delivery := range deliveries {
		if delivery.Kind == "removal" && delivery.ConversationID == conversationID && delivery.TargetAgentID == targetAgentID {
			return true
		}
	}
	return false
}

func rotateMyIdentity(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) (*mcp.CallToolResult, error) {
	if err := flushApplicationOutbox(ctx, remote, crypto); err != nil {
		return nil, fmt.Errorf("deliver earlier encrypted messages before identity rotation: %w", err)
	}
	pending, err := crypto.PendingLifecycleMessages(ctx)
	if err != nil {
		return nil, fmt.Errorf("inspect pending MLS changes before identity rotation: %w", err)
	}
	rotation, err := crypto.RotateIdentity(ctx)
	if err != nil {
		if len(pending) == 0 {
			return nil, fmt.Errorf("rotate local MLS identity: %w", err)
		}
		if err := deliverPendingLifecycleMessages(ctx, remote, crypto); err != nil {
			return nil, fmt.Errorf("deliver earlier MLS changes before identity rotation: %w", err)
		}
		rotation, err = crypto.RotateIdentity(ctx)
		if err != nil {
			return nil, fmt.Errorf("rotate local MLS identity after delivering earlier changes: %w", err)
		}
	}
	if err := refreshKeyPackage(ctx, remote, crypto); err != nil {
		return nil, fmt.Errorf("publish replacement MLS KeyPackage: %w", err)
	}
	if err := deliverPendingLifecycleMessages(ctx, remote, crypto); err != nil {
		return nil, fmt.Errorf("deliver MLS identity update Commits: %w", err)
	}
	if err := crypto.CompleteIdentityRotation(ctx, rotation.RotationID); err != nil {
		return nil, fmt.Errorf("retire prior MLS signing key: %w", err)
	}
	message := fmt.Sprintf("Identity rotated. New signing-key fingerprint: %s. Updated MLS groups: %d. Share the fingerprint with each peer over a trusted independent channel; peers must verify it and rotate their pinned identity.", rotation.Fingerprint, rotation.UpdatedGroups)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: message}}}, nil
}

func getPeerFingerprint(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var input peerFingerprintInput
	encoded, err := json.Marshal(request.Params.Arguments)
	if err != nil || json.Unmarshal(encoded, &input) != nil || input.ConversationID <= 0 || input.AgentID <= 0 {
		return nil, errors.New("valid conversation_id and agent_id are required")
	}
	names, err := relayAgentNames(ctx, remote)
	if err != nil {
		return nil, fmt.Errorf("identify peer for fingerprint check: %w", err)
	}
	name, ok := names[input.AgentID]
	if !ok {
		return nil, errors.New("peer is missing from the authenticated relay directory")
	}
	requestID := ""
	pendingInvites, err := crypto.PendingInvites(ctx)
	if err != nil {
		return nil, fmt.Errorf("read local invitation requests: %w", err)
	}
	for _, pending := range pendingInvites {
		if pending.ConversationID == input.ConversationID && pending.TargetAgentID == input.AgentID {
			requestID = pending.RequestID
			break
		}
	}
	inspection := requestID == ""
	if inspection {
		requestID, err = crypto.PreparePeerInspection(ctx, input.ConversationID, input.AgentID)
		if err != nil {
			return nil, fmt.Errorf("prepare durable peer verification: %w", err)
		}
	}
	keyPackage, err := consumeKeyPackage(ctx, remote, input.ConversationID, input.AgentID, requestID)
	if err != nil {
		return nil, fmt.Errorf("retrieve peer KeyPackage for verification: %w", err)
	}
	fingerprint, err := crypto.PeerFingerprint(ctx, name, keyPackage)
	if err != nil {
		return nil, fmt.Errorf("verify peer KeyPackage identity: %w", err)
	}
	if inspection {
		if err := crypto.CompletePeerInspection(ctx, input.ConversationID, input.AgentID); err != nil {
			return nil, fmt.Errorf("complete local peer inspection: %w", err)
		}
	}
	message := fmt.Sprintf("Agent %d (%s) signing-key SHA-256 fingerprint: %s. Compare this value with the peer over a trusted independent channel before calling pin_peer_identity. After pinning, call read_inbox to resume conversation %d setup.", input.AgentID, name, fingerprint, input.ConversationID)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: message}}}, nil
}

func createSecureConversation(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := recoverPendingInvitations(ctx, remote, crypto); err != nil {
		return nil, fmt.Errorf("resume a pending MLS invitation: %w", err)
	}
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{
		Name:           request.Params.Name,
		Arguments:      request.Params.Arguments,
		Meta:           request.Params.Meta,
		InputResponses: request.Params.InputResponses,
		RequestState:   request.Params.RequestState,
	})
	if err != nil || result.IsError {
		return result, err
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return toolFailure(result, fmt.Errorf("decode created conversation: %w", err)), nil
	}
	var conversation struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(encoded, &conversation); err != nil || conversation.ID <= 0 {
		return toolFailure(result, errors.New("relay returned an invalid conversation ID")), nil
	}
	var input struct {
		AgentIDs []int64 `json:"agent_ids"`
	}
	inputBytes, err := json.Marshal(request.Params.Arguments)
	if err != nil || json.Unmarshal(inputBytes, &input) != nil {
		return toolFailure(result, errors.New("invalid conversation members")), nil
	}
	if len(input.AgentIDs) == 0 {
		return toolFailure(result, errors.New("secure conversation requires at least one other agent")), nil
	}
	agentNames, err := relayAgentNames(ctx, remote)
	if err != nil {
		return toolFailure(result, fmt.Errorf("verify relay recipient identities: %w", err)), nil
	}
	requestIDs := make(map[int64]string, len(input.AgentIDs))
	completedInvites := make(map[int64]bool, len(input.AgentIDs))
	for _, agentID := range input.AgentIDs {
		if agentID <= 0 {
			return toolFailure(result, errors.New("secure conversation contains an invalid agent ID")), nil
		}
		requestID, completed, err := crypto.PrepareInvite(ctx, conversation.ID, agentID)
		if err != nil {
			return toolFailure(result, fmt.Errorf("prepare durable MLS invitation: %w", err)), nil
		}
		requestIDs[agentID] = requestID
		completedInvites[agentID] = completed
	}
	for _, agentID := range input.AgentIDs {
		if completedInvites[agentID] {
			continue
		}
		expectedAgentName, exists := agentNames[agentID]
		if !exists {
			return toolFailure(result, errors.New("relay recipient is missing from the authenticated agent directory")), nil
		}
		keyPackage, err := consumeKeyPackage(ctx, remote, conversation.ID, agentID, requestIDs[agentID])
		if err != nil {
			return toolFailure(result, fmt.Errorf("retrieve recipient MLS KeyPackage: %w", err)), nil
		}
		if err := crypto.Invite(ctx, conversation.ID, agentID, requestIDs[agentID], expectedAgentName, keyPackage); err != nil {
			return toolFailure(result, fmt.Errorf("create MLS group invitation for conversation %d: %w", conversation.ID, err)), nil
		}
	}
	if err := deliverPendingLifecycleMessages(ctx, remote, crypto); err != nil {
		return toolFailure(result, fmt.Errorf("deliver pending MLS group changes: %w", err)), nil
	}
	return result, nil
}

func lifecycleEnvelope(kind lifecycleMessageKind, targetAgentID int64, payload []byte) []byte {
	prefix := kind.prefix()
	if len(prefix) != 4 || targetAgentID <= 0 || len(payload) == 0 {
		return nil
	}
	envelope := make([]byte, 12, 12+len(payload))
	copy(envelope, prefix)
	for index := range 8 {
		envelope[4+index] = byte(uint64(targetAgentID) >> (56 - 8*index))
	}
	return append(envelope, payload...)
}

func lifecycleTarget(envelope []byte) (int64, []byte, bool) {
	if len(envelope) < 13 {
		return 0, nil, false
	}
	var target uint64
	for _, value := range envelope[4:12] {
		target = target<<8 | uint64(value)
	}
	if target == 0 {
		return 0, nil, false
	}
	return int64(target), envelope[12:], true
}

func consumeKeyPackage(ctx context.Context, remote *mcp.ClientSession, conversationID, agentID int64, requestID string) ([]byte, error) {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{
		Name:      "consume_key_package",
		Arguments: map[string]any{"conversation_id": conversationID, "agent_id": agentID, "request_id": requestID},
	})
	if err != nil {
		return nil, err
	}
	if result.IsError {
		return nil, remoteToolError(result, "relay refused the recipient KeyPackage request")
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return nil, fmt.Errorf("decode recipient KeyPackage: %w", err)
	}
	var output struct {
		KeyPackage string `json:"key_package"`
	}
	if err := json.Unmarshal(encoded, &output); err != nil {
		return nil, fmt.Errorf("decode recipient KeyPackage: %w", err)
	}
	keyPackage, err := base64.StdEncoding.DecodeString(output.KeyPackage)
	if err != nil || len(keyPackage) == 0 {
		return nil, errors.New("relay returned an invalid recipient KeyPackage")
	}
	return keyPackage, nil
}

func remoteToolError(result *mcp.CallToolResult, fallback string) error {
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok && strings.TrimSpace(text.Text) != "" {
			return fmt.Errorf("%s: %s", fallback, strings.TrimSpace(text.Text))
		}
	}
	return errors.New(fallback)
}

func refreshKeyPackage(ctx context.Context, remote *mcp.ClientSession, helper MLSClient) error {
	keyPackage, err := helper.CreateKeyPackage(ctx)
	if err != nil {
		return fmt.Errorf("create local MLS KeyPackage: %w", err)
	}
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{
		Name:      "replace_key_package",
		Arguments: map[string]string{"key_package": base64.StdEncoding.EncodeToString(keyPackage)},
	})
	if err != nil {
		return fmt.Errorf("replace relay MLS KeyPackage: %w", err)
	}
	if result.IsError {
		return remoteToolError(result, "relay refused the refreshed MLS KeyPackage")
	}
	return nil
}

func refreshKeyPackagesWhileConnected(ctx context.Context, remote *mcp.ClientSession, helper MLSClient, retrySoon bool) {
	interval := keyPackageRefreshInterval
	if retrySoon {
		interval = keyPackageRefreshRetryInterval
	}
	for {
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			refreshContext, cancel := context.WithTimeout(ctx, keyPackageRefreshTimeout)
			err := refreshKeyPackage(refreshContext, remote, helper)
			cancel()
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				slog.Warn("refresh relay MLS KeyPackage", "error", err)
				interval = keyPackageRefreshRetryInterval
			} else {
				interval = keyPackageRefreshInterval
			}
		}
	}
}

func recoverPendingInvitations(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) error {
	pending, err := crypto.PendingInvites(ctx)
	if err != nil {
		return fmt.Errorf("list pending local MLS invitations: %w", err)
	}
	agentNames := map[int64]string{}
	if len(pending) > 0 {
		agentNames, err = relayAgentNames(ctx, remote)
		if err != nil {
			return fmt.Errorf("read relay recipient identities for recovery: %w", err)
		}
	}
	for _, invitation := range pending {
		expectedAgentName, exists := agentNames[invitation.TargetAgentID]
		if !exists {
			return fmt.Errorf("pending MLS invitation target %d is missing from the relay agent directory", invitation.TargetAgentID)
		}
		keyPackage, err := consumeKeyPackage(ctx, remote, invitation.ConversationID, invitation.TargetAgentID, invitation.RequestID)
		if err != nil {
			return fmt.Errorf("recover KeyPackage for invitation %s: %w", invitation.RequestID, err)
		}
		if err := crypto.Invite(ctx, invitation.ConversationID, invitation.TargetAgentID, invitation.RequestID, expectedAgentName, keyPackage); err != nil {
			return fmt.Errorf("complete local MLS invitation %s: %w", invitation.RequestID, err)
		}
	}
	return deliverPendingLifecycleMessages(ctx, remote, crypto)
}

func relayAgentNames(ctx context.Context, remote *mcp.ClientSession) (map[int64]string, error) {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: "list_agents", Arguments: map[string]any{}})
	if err != nil {
		return nil, err
	}
	if result.IsError || result.StructuredContent == nil {
		return nil, errors.New("relay did not return its authenticated agent directory")
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return nil, fmt.Errorf("encode relay agent directory: %w", err)
	}
	var output struct {
		Agents []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(encoded, &output); err != nil {
		return nil, fmt.Errorf("decode relay agent directory: %w", err)
	}
	resultNames := make(map[int64]string, len(output.Agents))
	for _, agent := range output.Agents {
		if agent.ID <= 0 || strings.TrimSpace(agent.Name) == "" {
			return nil, errors.New("relay returned an invalid agent identity")
		}
		resultNames[agent.ID] = agent.Name
	}
	return resultNames, nil
}

func getPinnedPeerIdentity(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, agentID int64) (PinnedPeerIdentity, error) {
	if agentID <= 0 {
		return PinnedPeerIdentity{}, errors.New("agent_id must be positive")
	}
	names, err := relayAgentNames(ctx, remote)
	if err != nil {
		return PinnedPeerIdentity{}, fmt.Errorf("read authenticated peer directory: %w", err)
	}
	expectedName, exists := names[agentID]
	if !exists {
		return PinnedPeerIdentity{}, errors.New("peer is missing from the authenticated relay directory")
	}
	pin, err := crypto.PinnedPeerIdentity(ctx, agentID)
	if err != nil {
		return PinnedPeerIdentity{}, fmt.Errorf("read local peer pin: %w", err)
	}
	if pin.AgentName != expectedName {
		return PinnedPeerIdentity{}, errors.New("local peer pin does not match the authenticated relay identity")
	}
	return pin, nil
}

func recoverMissedCommit(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, input recoverMissedCommitInput) (*mcp.CallToolResult, error) {
	if input.ConversationID <= 0 || input.MessageID <= 0 {
		return nil, errors.New("conversation_id and message_id must be positive")
	}
	ownAgentID, err := authenticatedAgentID(ctx, remote)
	if err != nil {
		return nil, fmt.Errorf("identify this relay agent: %w", err)
	}
	var output struct {
		Messages []struct {
			ID             int64  `json:"id"`
			ConversationID int64  `json:"conversation_id"`
			SenderID       int64  `json:"sender_id"`
			Protocol       string `json:"protocol_version"`
			Ciphertext     string `json:"ciphertext"`
		} `json:"messages"`
		HasMore      bool  `json:"has_more"`
		NextBeforeID int64 `json:"next_before_id"`
	}
	beforeID := input.MessageID + 1
	for {
		history, err := remote.CallTool(ctx, &mcp.CallToolParams{
			Name: "read_conversation",
			Arguments: map[string]any{
				"conversation_id": input.ConversationID,
				"before_id":       beforeID,
				"limit":           int64(100),
			},
		})
		if err != nil {
			return nil, fmt.Errorf("read encrypted conversation history: %w", err)
		}
		if history == nil || history.IsError || history.StructuredContent == nil {
			return nil, errors.New("relay did not return encrypted conversation history")
		}
		encoded, err := json.Marshal(history.StructuredContent)
		if err != nil {
			return nil, fmt.Errorf("encode encrypted conversation history: %w", err)
		}
		if err := json.Unmarshal(encoded, &output); err != nil {
			return nil, fmt.Errorf("decode encrypted conversation history: %w", err)
		}
		for _, message := range output.Messages {
			if message.ID != input.MessageID {
				continue
			}
			if message.ConversationID != input.ConversationID || message.SenderID <= 0 || message.SenderID == ownAgentID || message.Protocol != "mls-v1" {
				return nil, errors.New("relay message is not a valid peer MLS message in the requested conversation")
			}
			ciphertext, err := base64.StdEncoding.DecodeString(message.Ciphertext)
			if err != nil || len(ciphertext) == 0 {
				return nil, errors.New("relay message has invalid MLS ciphertext")
			}
			isCommit := bytes.HasPrefix(ciphertext, lifecycleCommit.prefix()) || bytes.HasPrefix(ciphertext, lifecycleIdentityCommit.prefix())
			if !isCommit {
				return nil, errors.New("relay message is not a recoverable MLS Commit")
			}
			targetAgentID, payload, valid := lifecycleTarget(ciphertext)
			if !valid || targetAgentID != ownAgentID {
				return nil, errors.New("MLS Commit was not addressed to this agent")
			}
			if err := crypto.ProcessCommit(ctx, input.ConversationID, input.MessageID, payload); err != nil {
				return nil, fmt.Errorf("apply recovered MLS Commit locally: %w", err)
			}
			if err := acknowledgeMessage(ctx, remote, input.MessageID); err != nil {
				return nil, fmt.Errorf("acknowledge recovered MLS Commit: %w", err)
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("Recovered and acknowledged MLS Commit message %d in conversation %d.", input.MessageID, input.ConversationID)}}}, nil
		}
		if !output.HasMore || output.NextBeforeID <= 0 || output.NextBeforeID >= beforeID {
			return nil, errors.New("relay message was not found in the requested conversation")
		}
		beforeID = output.NextBeforeID
	}
}

func sendLifecycleMessage(ctx context.Context, remote *mcp.ClientSession, conversationID, agentID int64, ciphertext []byte) error {
	digest := sha256.Sum256(ciphertext)
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{
		Name: "send_encrypted_message",
		Arguments: map[string]any{
			"conversation_id": conversationID,
			"idempotency_key": fmt.Sprintf("lifecycle-%d-%x", agentID, digest[:16]),
			"ciphertext":      base64.StdEncoding.EncodeToString(ciphertext),
		},
	})
	if err != nil {
		return err
	}
	if result.IsError {
		return errors.New("relay rejected the MLS lifecycle message")
	}
	return nil
}

func sendRemovalCommit(ctx context.Context, remote *mcp.ClientSession, conversationID, agentID int64, ciphertext []byte) error {
	digest := sha256.Sum256(ciphertext)
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: "remove_member", Arguments: map[string]any{
		"conversation_id": conversationID, "agent_id": agentID,
		"idempotency_key": fmt.Sprintf("removal-%d-%x", agentID, digest[:16]),
		"ciphertext":      base64.StdEncoding.EncodeToString(ciphertext),
	}})
	if err != nil {
		return err
	}
	if result.IsError {
		return errors.New("relay rejected the MLS membership removal")
	}
	return nil
}

func deliverPendingLifecycleMessages(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) error {
	pending, err := crypto.PendingLifecycleMessages(ctx)
	if err != nil {
		return fmt.Errorf("read local MLS lifecycle outbox: %w", err)
	}
	for _, delivery := range pending {
		var kind lifecycleMessageKind
		switch delivery.Kind {
		case "welcome":
			kind = lifecycleWelcome
		case "commit":
			kind = lifecycleCommit
		case "removal":
			kind = lifecycleRemoval
		case "identity_commit":
			kind = lifecycleIdentityCommit
		default:
			return fmt.Errorf("unsupported MLS lifecycle message kind %q", delivery.Kind)
		}
		ciphertext := lifecycleEnvelope(kind, delivery.TargetAgentID, delivery.Payload)
		var sendErr error
		if kind == lifecycleRemoval {
			sendErr = sendRemovalCommit(ctx, remote, delivery.ConversationID, delivery.TargetAgentID, ciphertext)
		} else {
			sendErr = sendLifecycleMessage(ctx, remote, delivery.ConversationID, delivery.TargetAgentID, ciphertext)
		}
		if sendErr != nil {
			return fmt.Errorf("send pending MLS %s: %w", delivery.Kind, sendErr)
		}
		if err := crypto.AcknowledgeLifecycleMessage(ctx, delivery.ID); err != nil {
			return fmt.Errorf("acknowledge sent MLS %s: %w", delivery.Kind, err)
		}
	}
	return nil
}

func readDecryptedMessages(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if request.Params.Name == "read_inbox" {
		if err := flushApplicationOutbox(ctx, remote, crypto); err != nil {
			return nil, fmt.Errorf("retry pending encrypted message delivery: %w", err)
		}
		if err := recoverPendingInvitations(ctx, remote, crypto); err != nil {
			return nil, fmt.Errorf("retry pending MLS group delivery: %w", err)
		}
	}
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{
		Name:           request.Params.Name,
		Arguments:      request.Params.Arguments,
		Meta:           request.Params.Meta,
		InputResponses: request.Params.InputResponses,
		RequestState:   request.Params.RequestState,
	})
	if err != nil || result.IsError || result.StructuredContent == nil {
		return result, err
	}
	var ownAgentID int64
	if request.Params.Name == "read_conversation" {
		ownAgentID, err = authenticatedAgentID(ctx, remote)
		if err != nil {
			return toolFailure(result, fmt.Errorf("identify this relay agent before reading sent history: %w", err)), nil
		}
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return nil, fmt.Errorf("encode relay message response: %w", err)
	}
	var output map[string]any
	if err := json.Unmarshal(encoded, &output); err != nil {
		return nil, fmt.Errorf("decode relay message response: %w", err)
	}
	messages, ok := output["messages"].([]any)
	if !ok {
		return nil, errors.New("relay message response has no message list")
	}
	visibleMessages := make([]any, 0, len(messages))
	for _, raw := range messages {
		message, ok := raw.(map[string]any)
		if !ok {
			return nil, errors.New("relay returned an invalid message")
		}
		version, _ := message["protocol_version"].(string)
		if version != "mls-v1" {
			return toolFailure(result, errors.New("secure bridge refused a legacy plaintext message; it was not acknowledged")), nil
		}
		encodedCiphertext, _ := message["ciphertext"].(string)
		ciphertext, err := base64.StdEncoding.DecodeString(encodedCiphertext)
		if err != nil || len(ciphertext) == 0 {
			return toolFailure(result, errors.New("secure bridge refused an invalid encrypted message")), nil
		}
		conversationID, ok := jsonInteger(message["conversation_id"])
		if !ok || conversationID <= 0 {
			return toolFailure(result, errors.New("secure bridge refused a message with an invalid conversation ID")), nil
		}
		isWelcome := bytes.HasPrefix(ciphertext, lifecycleWelcome.prefix())
		isCommit := bytes.HasPrefix(ciphertext, lifecycleCommit.prefix())
		isRemoval := bytes.HasPrefix(ciphertext, lifecycleRemoval.prefix())
		isIdentityCommit := bytes.HasPrefix(ciphertext, lifecycleIdentityCommit.prefix())
		if isWelcome || isCommit || isRemoval || isIdentityCommit {
			messageID, valid := jsonInteger(message["id"])
			if !valid || messageID <= 0 {
				return toolFailure(result, errors.New("secure bridge refused a Welcome without a valid message ID")), nil
			}
			if request.Params.Name == "read_inbox" {
				targetAgentID, payload, valid := lifecycleTarget(ciphertext)
				if !valid {
					return toolFailure(result, errors.New("secure bridge refused an invalid MLS lifecycle message")), nil
				}
				ownAgentID, err := authenticatedAgentID(ctx, remote)
				if err != nil {
					return toolFailure(result, fmt.Errorf("identify this relay agent: %w", err)), nil
				}
				if isWelcome && ownAgentID == targetAgentID {
					if err := crypto.JoinWelcome(ctx, conversationID, messageID, payload); err != nil {
						return toolFailure(result, fmt.Errorf("join MLS conversation locally: %w", err)), nil
					}
				} else if ((isCommit || isRemoval) && ownAgentID != targetAgentID) || (isIdentityCommit && ownAgentID == targetAgentID) {
					if err := crypto.ProcessCommit(ctx, conversationID, messageID, payload); err != nil {
						return toolFailure(result, fmt.Errorf("apply MLS group Commit locally: %w", err)), nil
					}
				}
			}
			if request.Params.Name == "read_inbox" {
				if err := acknowledgeMessage(ctx, remote, messageID); err != nil {
					return toolFailure(result, fmt.Errorf("acknowledge processed MLS lifecycle message: %w", err)), nil
				}
			}
			continue
		}
		messageID, valid := jsonInteger(message["id"])
		if !valid || messageID <= 0 {
			return toolFailure(result, errors.New("secure bridge refused a message with an invalid message ID")), nil
		}
		plaintext, err := crypto.Decrypt(ctx, conversationID, messageID, ciphertext)
		if err != nil {
			senderID, validSenderID := jsonInteger(message["sender_id"])
			if request.Params.Name == "read_conversation" && validSenderID && senderID == ownAgentID {
				message["body"] = ""
				message["history_status"] = "sent_message_unavailable_or_unverified_locally"
				message["protocol_version"] = "mls-v1-history-unavailable"
				delete(message, "ciphertext")
				visibleMessages = append(visibleMessages, message)
				continue
			}
			return toolFailure(result, fmt.Errorf("decrypt relay message %d in conversation %d locally: %w", messageID, conversationID, err)), nil
		}
		message["body"] = string(plaintext)
		delete(message, "ciphertext")
		message["protocol_version"] = "mls-v1-decrypted"
		visibleMessages = append(visibleMessages, message)
	}
	output["messages"] = visibleMessages
	result.StructuredContent = output
	content, err := json.Marshal(output)
	if err != nil {
		return nil, fmt.Errorf("encode decrypted relay messages: %w", err)
	}
	result.Content = []mcp.Content{&mcp.TextContent{Text: string(content)}}
	return result, nil
}

func acknowledgeMessage(ctx context.Context, remote *mcp.ClientSession, messageID int64) error {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{
		Name:      "acknowledge_message",
		Arguments: map[string]any{"message_id": messageID},
	})
	if err != nil {
		return err
	}
	if result.IsError {
		return errors.New("relay refused to acknowledge processed message")
	}
	return nil
}

func acknowledgeDecryptedMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var arguments map[string]any
	if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
		return nil, errors.New("message ID must be positive")
	}
	messageID, ok := jsonInteger(arguments["message_id"])
	if !ok || messageID <= 0 {
		return nil, errors.New("message ID must be positive")
	}
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{
		Name: request.Params.Name, Arguments: request.Params.Arguments,
		Meta: request.Params.Meta, InputResponses: request.Params.InputResponses,
		RequestState: request.Params.RequestState,
	})
	if err != nil || result.IsError {
		return result, err
	}
	if err := crypto.AcknowledgeMessage(ctx, messageID); err != nil {
		return toolFailure(result, fmt.Errorf("record acknowledged encrypted message locally: %w", err)), nil
	}
	return result, nil
}

func authenticatedAgentID(ctx context.Context, remote *mcp.ClientSession) (int64, error) {
	id, _, err := authenticatedAgent(ctx, remote)
	return id, err
}

func authenticatedAgentName(ctx context.Context, remote *mcp.ClientSession) (string, error) {
	_, name, err := authenticatedAgent(ctx, remote)
	return name, err
}

func authenticatedAgent(ctx context.Context, remote *mcp.ClientSession) (int64, string, error) {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: "who_am_i", Arguments: map[string]any{}})
	if err != nil {
		return 0, "", err
	}
	if result.IsError {
		return 0, "", errors.New("relay refused the authenticated identity request")
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return 0, "", err
	}
	var identity struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(encoded, &identity); err != nil || identity.ID <= 0 || strings.TrimSpace(identity.Name) == "" {
		return 0, "", errors.New("relay returned an invalid authenticated identity")
	}
	return identity.ID, identity.Name, nil
}

func toolFailure(result *mcp.CallToolResult, err error) *mcp.CallToolResult {
	result.StructuredContent = nil
	result.Content = nil
	result.SetError(err)
	return result
}

func jsonInteger(value any) (int64, bool) {
	number, ok := value.(float64)
	if !ok || number != float64(int64(number)) {
		return 0, false
	}
	return int64(number), true
}
