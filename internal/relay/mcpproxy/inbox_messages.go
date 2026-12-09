// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// processRelayLifecycleMessage applies lifecycle ciphertext before acknowledging an inbox record.
func processRelayLifecycleMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, readContext relayReadContext, kind lifecycleMessageKind, message map[string]any, conversationID int64, ciphertext []byte) error {
	if readContext.ToolName != "read_inbox" {
		return nil
	}
	messageID, ok := jsonInteger(message["id"])
	if !ok || messageID <= 0 {
		return errors.New("secure bridge refused a Welcome without a valid message ID")
	}
	if err := applyInboxLifecycleMessage(ctx, remote, crypto, kind, messageID, conversationID, ciphertext); err != nil {
		return err
	}
	return acknowledgeLifecycleRelayMessage(ctx, remote, messageID)
}

// applyInboxLifecycleMessage authenticates the target before joining or advancing local group state.
func applyInboxLifecycleMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, kind lifecycleMessageKind, messageID, conversationID int64, ciphertext []byte) error {
	targetAgentID, payload, valid := lifecycleTarget(ciphertext)
	if !valid {
		return errors.New("secure bridge refused an invalid MLS lifecycle message")
	}
	agentID, err := authenticatedAgentID(ctx, remote)
	if err != nil {
		return fmt.Errorf("identify this relay agent: %w", err)
	}
	return applyLifecycleForAgent(ctx, crypto, kind, agentID, targetAgentID, conversationID, messageID, payload)
}

// applyLifecycleForAgent preserves the MLS welcome and commit routing rules for this installation.
func applyLifecycleForAgent(ctx context.Context, crypto MLSClient, kind lifecycleMessageKind, ownAgentID, targetAgentID, conversationID, messageID int64, payload []byte) error {
	if kind == lifecycleWelcome && ownAgentID == targetAgentID {
		return joinLocalMLSGroup(ctx, crypto, conversationID, messageID, payload)
	}
	if shouldProcessLifecycleCommit(kind, ownAgentID, targetAgentID) {
		return processLocalMLSCommit(ctx, crypto, conversationID, messageID, payload)
	}
	return nil
}

// shouldProcessLifecycleCommit decides which targeted lifecycle envelopes advance this member's epoch.
func shouldProcessLifecycleCommit(kind lifecycleMessageKind, ownAgentID, targetAgentID int64) bool {
	return (kind == lifecycleCommit || kind == lifecycleRemoval) && ownAgentID != targetAgentID ||
		kind == lifecycleIdentityCommit && ownAgentID == targetAgentID
}

// joinLocalMLSGroup joins from Welcome before the inbox receipt is created.
func joinLocalMLSGroup(ctx context.Context, crypto MLSClient, conversationID, messageID int64, welcome []byte) error {
	if err := crypto.JoinWelcome(ctx, conversationID, messageID, welcome); err != nil {
		return fmt.Errorf("join MLS conversation locally: %w", err)
	}
	return nil
}

// processLocalMLSCommit merges an authenticated Commit before the inbox receipt is created.
func processLocalMLSCommit(ctx context.Context, crypto MLSClient, conversationID, messageID int64, payload []byte) error {
	if err := crypto.ProcessCommit(ctx, conversationID, messageID, payload); err != nil {
		return fmt.Errorf("apply MLS group Commit locally: %w", err)
	}
	return nil
}

// acknowledgeLifecycleRelayMessage records receipt only after local Welcome or Commit processing.
func acknowledgeLifecycleRelayMessage(ctx context.Context, remote *mcp.ClientSession, messageID int64) error {
	if err := acknowledgeMessage(ctx, remote, messageID); err != nil {
		return fmt.Errorf("acknowledge processed MLS lifecycle message: %w", err)
	}
	return nil
}

// decryptRelayApplicationMessage opens peer ciphertext or marks unavailable local sent history.
func decryptRelayApplicationMessage(ctx context.Context, crypto MLSClient, readContext relayReadContext, message map[string]any, conversationID int64, ciphertext []byte) (map[string]any, bool, error) {
	messageID, ok := jsonInteger(message["id"])
	if !ok || messageID <= 0 {
		return nil, false, errors.New("secure bridge refused a message with an invalid message ID")
	}
	decrypted, err := crypto.Decrypt(ctx, conversationID, messageID, ciphertext)
	if err != nil {
		return failedRelayDecryption(message, readContext, conversationID, messageID, err)
	}
	return decryptedApplicationMessage(message, decrypted), true, nil
}

// failedRelayDecryption distinguishes unavailable sender history from an unreadable peer message.
func failedRelayDecryption(message map[string]any, readContext relayReadContext, conversationID, messageID int64, cause error) (map[string]any, bool, error) {
	senderID, validSender := jsonInteger(message["sender_id"])
	if readContext.ToolName == "read_conversation" && validSender && senderID == readContext.OwnAgentID {
		return unavailableSentHistory(message), true, nil
	}
	return nil, false, fmt.Errorf("decrypt relay message %d in conversation %d locally: %w", messageID, conversationID, cause)
}

// unavailableSentHistory avoids processing the sender's own MLS ratchet message as peer traffic.
func unavailableSentHistory(message map[string]any) map[string]any {
	message["body"] = ""
	message["history_status"] = "sent_message_unavailable_or_unverified_locally"
	message["protocol_version"] = "mls-v1-history-unavailable"
	delete(message, "ciphertext")
	delete(message, mlsSenderIdentityField)
	delete(message, mlsSenderFingerprintField)
	return message
}

// mlsSenderIdentityField and mlsSenderFingerprintField carry the
// MLS-proven sender of a decrypted message. The bridge always overwrites
// them, so a value the relay put there never survives.
const (
	// senderSessionField is the session label the sender claims; see
	// [sessionHeaderPrefix].
	senderSessionField        = "sender_session"
	mlsSenderIdentityField    = "mls_sender_identity"
	mlsSenderFingerprintField = "mls_sender_fingerprint"
)

// routeReplies records where replies and questions to message's sender go.
func routeReplies(message map[string]any, header plaintextHeader) {
	markSessionRequest(message, header)
	rememberReplyTarget(message)
	markAskUserVia(message)
}

// refusalOf names why a decrypted message must not be shown: the relay
// changed its target session, or a header line failed to parse, which
// could pass off an unchecked answer as a real one. Empty means show it.
func refusalOf(message map[string]any, header plaintextHeader, body string) string {
	switch {
	case !routedAsEncrypted(message, header.target):
		return "refused_relay_changed_target_session"
	case malformedHeader(body):
		return "refused_malformed_header"
	}
	return ""
}

// decryptedApplicationMessage removes ciphertext after local MLS
// authentication succeeds and records the proven sender, empty when unknown.
func decryptedApplicationMessage(message map[string]any, decrypted DecryptedMessage) map[string]any {
	header, body := readPlaintextHeader(string(decrypted.Plaintext))
	if refusal := refusalOf(message, header, body); refusal != "" {
		return refusedMessage(message, decrypted, refusal)
	}
	message["body"] = body
	if header.session != "" {
		message[senderSessionField] = header.session
	}
	routeReplies(message, header)
	message[mlsSenderIdentityField] = decrypted.Sender.Identity
	message[mlsSenderFingerprintField] = decrypted.Sender.Fingerprint
	delete(message, "ciphertext")
	message["protocol_version"] = "mls-v1-decrypted"
	return message
}
