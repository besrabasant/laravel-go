// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"fmt"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerSecureTools adds the MLS-aware application, identity, and recovery tools.
func registerSecureTools(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex, sendRegistered bool) {
	registerSecureApplicationTools(server, remote, crypto, lock, sendRegistered)
	registerPeerIdentityTools(server, remote, crypto)
	registerIdentityLifecycleTools(server, remote, crypto, lock)
}

// registerSecureApplicationTools replaces raw message and membership mutation paths.
func registerSecureApplicationTools(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex, sendRegistered bool) {
	if !sendRegistered {
		registerSecureSendTool(server, remote, crypto, lock)
	}
	registerSecureRemovalTool(server, remote, crypto, lock)
	registerSessionRequestTools(server, remote, crypto, lock)
}

// registerSecureSendTool adds send_message when the relay does not expose that tool.
func registerSecureSendTool(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex) {
	mcp.AddTool[encryptedSendInput, any](server, &mcp.Tool{Name: "send_message", Description: sendToolDescription, OutputSchema: sentMessageSchema(), Annotations: &mcp.ToolAnnotations{IdempotentHint: true}}, func(ctx context.Context, request *mcp.CallToolRequest, _ encryptedSendInput) (*mcp.CallToolResult, any, error) {
		result, err := runApplicationOperation(ctx, remote, crypto, lock, request)
		return result, nil, err
	})
}

// registerSecureRemovalTool exposes authenticated MLS member removal.
func registerSecureRemovalTool(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex) {
	mcp.AddTool[secureRemoveMemberInput, any](server, &mcp.Tool{Name: "remove_member", Description: "Create an MLS removal Commit locally and remove a conversation member", Annotations: &mcp.ToolAnnotations{IdempotentHint: true}}, func(ctx context.Context, request *mcp.CallToolRequest, _ secureRemoveMemberInput) (*mcp.CallToolResult, any, error) {
		result, err := runApplicationOperation(ctx, remote, crypto, lock, request)
		return result, nil, err
	})
}

// registerPeerIdentityTools exposes fingerprint verification and local pin management.
func registerPeerIdentityTools(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient) {
	registerFingerprintTool(server, remote, crypto)
	registerPinTools(server, remote, crypto)
}

// registerFingerprintTool exposes the signed KeyPackage fingerprint for out-of-band checks.
func registerFingerprintTool(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient) {
	mcp.AddTool[peerFingerprintInput, any](server, &mcp.Tool{Name: "get_peer_fingerprint", Description: "Verify a peer KeyPackage locally and show its SHA-256 signing-key fingerprint for out-of-band comparison", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, func(ctx context.Context, request *mcp.CallToolRequest, _ peerFingerprintInput) (*mcp.CallToolResult, any, error) {
		result, err := getPeerFingerprint(ctx, remote, crypto, request)
		return result, nil, err
	})
}

// registerPinTools exposes authenticated local peer pin read, write, and rollover operations.
func registerPinTools(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient) {
	registerPinPeerTool(server, remote, crypto)
	registerGetPinTool(server, remote, crypto)
	registerRotatePinTool(server, remote, crypto)
}

// registerPinPeerTool stores a fingerprint after its out-of-band verification.
func registerPinPeerTool(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient) {
	mcp.AddTool[pinPeerIdentityInput, any](server, &mcp.Tool{Name: "pin_peer_identity", Description: "Pin a peer signing-key fingerprint only after a human has compared it out of band; pins cannot be silently replaced"}, func(ctx context.Context, _ *mcp.CallToolRequest, input pinPeerIdentityInput) (*mcp.CallToolResult, any, error) {
		return pinPeerIdentity(ctx, remote, crypto, input)
	})
}

// pinPeerIdentity resolves the authenticated relay name before recording a local pin.
func pinPeerIdentity(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, input pinPeerIdentityInput) (*mcp.CallToolResult, any, error) {
	if input.AgentID <= 0 {
		return nil, nil, fmt.Errorf("agent_id must be positive")
	}
	name, err := authenticatedPeerName(ctx, remote, input.AgentID)
	if err != nil {
		return nil, nil, err
	}
	if err := crypto.PinPeer(ctx, input.AgentID, name, input.Fingerprint); err != nil {
		return nil, nil, err
	}
	return nil, map[string]bool{"pinned": true}, nil
}

// registerGetPinTool exposes the current local pin and historical rollover values.
func registerGetPinTool(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient) {
	mcp.AddTool[getPinnedPeerIdentityInput, any](server, &mcp.Tool{Name: "get_pinned_peer_identity", Description: "Read this installation's current pinned signing-key fingerprint and retained rollover fingerprints for a peer; compare new fingerprints out of band before rotating the pin", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, func(ctx context.Context, _ *mcp.CallToolRequest, input getPinnedPeerIdentityInput) (*mcp.CallToolResult, any, error) {
		pin, err := getPinnedPeerIdentity(ctx, remote, crypto, input.AgentID)
		return nil, pin, err
	})
}

// registerRotatePinTool exposes owner-verified peer pin rollover.
func registerRotatePinTool(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient) {
	mcp.AddTool[rotatePeerIdentityInput, any](server, &mcp.Tool{Name: "rotate_peer_identity_pin", Description: "After verifying the peer's new fingerprint over a trusted independent channel, move its current pin to trusted history and pin the new key; the old key remains trusted for existing MLS groups until their member updates are applied"}, func(ctx context.Context, _ *mcp.CallToolRequest, input rotatePeerIdentityInput) (*mcp.CallToolResult, any, error) {
		return rotatePeerIdentityPin(ctx, remote, crypto, input)
	})
}

// rotatePeerIdentityPin verifies the authenticated peer name before changing its pin.
func rotatePeerIdentityPin(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, input rotatePeerIdentityInput) (*mcp.CallToolResult, any, error) {
	if input.AgentID <= 0 {
		return nil, nil, fmt.Errorf("agent_id must be positive")
	}
	name, err := authenticatedPeerName(ctx, remote, input.AgentID)
	if err != nil {
		return nil, nil, err
	}
	if err := crypto.RotatePeerPin(ctx, input.AgentID, name, input.OldFingerprint, input.NewFingerprint); err != nil {
		return nil, nil, err
	}
	return nil, map[string]bool{"rotated": true}, nil
}

// registerIdentityLifecycleTools exposes self rotation and missed-commit recovery.
func registerIdentityLifecycleTools(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex) {
	registerSelfRotationTool(server, remote, crypto, lock)
	registerMissedCommitTool(server, remote, crypto, lock)
	registerSelfFingerprintTool(server, crypto)
}

// registerSelfRotationTool queues and delivers MLS identity update Commits.
func registerSelfRotationTool(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex) {
	mcp.AddTool[emptyToolInput, any](server, &mcp.Tool{Name: "rotate_my_identity", Description: "Rotate this installation's MLS signing identity, update all locally indexed groups, publish a replacement KeyPackage, and durably deliver the group update Commits. Peers must verify the new fingerprint out of band."}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyToolInput) (*mcp.CallToolResult, any, error) {
		lock.Lock()
		defer lock.Unlock()
		result, err := rotateMyIdentity(ctx, remote, crypto)
		return result, nil, err
	})
}

// registerMissedCommitTool exposes validation-before-acknowledgement MLS recovery.
func registerMissedCommitTool(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex) {
	mcp.AddTool[recoverMissedCommitInput, any](server, &mcp.Tool{Name: "recover_missed_commit", Description: "Recover a missed MLS Commit from encrypted conversation history after an epoch error; apply it locally and acknowledge only after MLS validation succeeds"}, func(ctx context.Context, _ *mcp.CallToolRequest, input recoverMissedCommitInput) (*mcp.CallToolResult, any, error) {
		lock.Lock()
		defer lock.Unlock()
		result, err := recoverMissedCommit(ctx, remote, crypto, input)
		return result, nil, err
	})
}

// registerSelfFingerprintTool lets peers verify this installation independently.
func registerSelfFingerprintTool(server *mcp.Server, crypto MLSClient) {
	mcp.AddTool[emptyToolInput, any](server, &mcp.Tool{Name: "my_identity_fingerprint", Description: "Show this agent installation's MLS signing-key fingerprint so a peer can verify it out of band", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyToolInput) (*mcp.CallToolResult, any, error) {
		fingerprint, err := crypto.SelfFingerprint(ctx)
		return nil, map[string]string{"fingerprint": fingerprint}, err
	})
}

// handleSecureRelayTool runs secure-only tools that replace relay operations.
func handleSecureRelayTool(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex, request *mcp.CallToolRequest) (*mcp.CallToolResult, bool, error) {
	switch request.Params.Name {
	case "create_conversation", "send_message", "remove_member":
		result, err := runApplicationOperation(ctx, remote, crypto, lock, request)
		return result, true, err
	case "read_inbox", "read_conversation":
		return runSecureReadOperation(ctx, remote, crypto, lock, request)
	case "acknowledge_message":
		result, err := acknowledgeDecryptedMessage(ctx, remote, crypto, request)
		return result, true, err
	default:
		return nil, false, nil
	}
}

// runApplicationOperation serializes sends, conversation changes, and member removal.
func runApplicationOperation(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	lock.Lock()
	defer lock.Unlock()
	switch request.Params.Name {
	case "create_conversation":
		return createSecureConversation(ctx, remote, crypto, request)
	case "send_message":
		return sendEncryptedMessage(ctx, remote, crypto, request)
	case "remove_member":
		return removeSecureMember(ctx, remote, crypto, request)
	default:
		return nil, fmt.Errorf("unsupported serialized relay operation %q", request.Params.Name)
	}
}

// runSecureReadOperation serializes inbox reads against local application sends.
func runSecureReadOperation(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex, request *mcp.CallToolRequest) (*mcp.CallToolResult, bool, error) {
	if request.Params.Name == "read_inbox" {
		lock.Lock()
		defer lock.Unlock()
	}
	result, err := readDecryptedMessages(ctx, remote, crypto, request)
	return result, true, err
}
