// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"app/internal/relay/replydelivery"
)

// autonomousRuntimeTimeout bounds provider resource usage for one received message.
const autonomousRuntimeTimeout = 5 * time.Minute

// antigravityRuntimeSettings limits each child session to relay communication tools.
const antigravityRuntimeSettings = `{"permissions":{"allow":["mcp(agent-relay/who_am_i)","mcp(agent-relay/read_inbox)","mcp(agent-relay/read_conversation)","mcp(agent-relay/send_message)","mcp(agent-relay/acknowledge_message)"],"deny":["read_file(*)","write_file(*)","command(*)","read_url(*)","execute_url(*)","download_url(*)","unsandboxed(*)"]}}`

// wakeAgentRuntime starts one noninteractive per-conversation provider turn
// without exposing plaintext in argv. A non-empty fallback adds the notice
// that the reply was written without the working-session context.
func wakeAgentRuntime(ctx context.Context, bridge autonomousBridge, message autonomousMessage, fallback replydelivery.FallbackReason) error {
	workingDirectory, err := createAutonomousWorkingDirectory(bridge.installationID, message.ConversationID)
	if err != nil {
		return err
	}
	return runAutonomousTurn(ctx, bridge, message, freshTurnPrompt(message, fallback), workingDirectory)
}

// createAutonomousWorkingDirectory reuses a private empty workspace so provider transcript sessions remain resumable.
func createAutonomousWorkingDirectory(installationID string, conversationID int64) (string, error) {
	if installationID == "" || conversationID <= 0 {
		return "", fmt.Errorf("relay installation and conversation are required for the provider workspace")
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find autonomous runtime cache: %w", err)
	}
	base := filepath.Join(cacheDir, "agent-relay", "runtime")
	return createPersistentAutonomousWorkspace(base, installationID, conversationID)
}

// createPersistentAutonomousWorkspace isolates provider history by installation and relay conversation.
func createPersistentAutonomousWorkspace(base, installationID string, conversationID int64) (string, error) {
	installationHash := sha256.Sum256([]byte(installationID))
	installationPath := filepath.Join(base, hex.EncodeToString(installationHash[:]))
	path := filepath.Join(installationPath, fmt.Sprintf("conversation-%d", conversationID))
	for _, directory := range []string{filepath.Dir(base), base, installationPath, path} {
		if err := protectAutonomousDirectory(directory); err != nil {
			return "", err
		}
	}
	return path, nil
}

// protectAutonomousDirectory creates owner-only storage for provider-managed transcript data.
func protectAutonomousDirectory(directory string) error {
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("create protected autonomous directory: %w", err)
	}
	if err := os.Chmod(directory, 0700); err != nil {
		return fmt.Errorf("protect autonomous directory: %w", err)
	}
	return nil
}
