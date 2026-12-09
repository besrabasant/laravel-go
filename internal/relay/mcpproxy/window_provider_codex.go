// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"app/internal/relay"
	"app/internal/relay/livesession"
	"app/internal/relay/replydelivery"
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func init() { registerWindowProvider(relay.ClientCodex, codexWindows{}) }

// codexWindows (adapter) names a Codex window by its thread and tells it
// about routed messages with a turn in that thread.
type codexWindows struct{}

// SessionKey finds the Codex thread.
func (codexWindows) SessionKey() providerSessionKey { return codexSessionKey{} }

// OfferSink pushes a fixed notice into the bridge's own thread.
func (codexWindows) OfferSink(bridge autonomousBridge) routedOfferSink {
	return codexThreadSink{names: pinnedSenderNames{pins: bridge.roster}, assigners: installationWorkAssigners(bridge.installationID)}
}

// codexSessionKey finds the Codex thread the bridge serves.
type codexSessionKey struct{}

// ProviderKey returns "codex:<thread-id>".
func (codexSessionKey) ProviderKey(ctx context.Context) (string, error) {
	locator, err := newCodexServedThread()
	if err != nil {
		return "", err
	}
	registration, err := locateConfirmed(ctx, locator, selfRegistrationAttempts, selfRegistrationRetryDelay)
	if err == nil {
		ownCodexThread.Store(&registration.Codex)
	}
	return "codex:" + string(registration.Codex.Thread), err
}

// sessionRetireTimeout bounds the retire call while the window closes.
const sessionRetireTimeout = 5 * time.Second

// startSessionWork registers this window's session, offers its targeted
// messages, and returns the step that retires the session when the bridge
// ends. After an in-place upgrade the newer bridge has rotated the secret,
// so a retire from the older one is refused and changes nothing.
func startSessionWork(ctx context.Context, remote *mcp.ClientSession, bridge autonomousBridge) func() {
	useSendRoutes(bridge.installationID)
	startOwnSession(ctx, remote, bridge.client)
	startSessionOfferPoller(ctx, remote, bridge)
	return func() { retireOwnSession(remote) }
}

// retireOwnSession revokes this bridge's session, if it has one.
func retireOwnSession(remote *mcp.ClientSession) {
	if ownSession.Load() == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), sessionRetireTimeout)
	defer cancel()
	_, _ = remote.CallTool(ctx, &mcp.CallToolParams{Name: "retire_session", Arguments: map[string]any{}})
}

// ownCodexThread is the Codex thread this bridge serves, found when the
// bridge registered its session.
var ownCodexThread atomic.Pointer[livesession.CodexTarget]

// codexThreadSink (adapter) starts or steers a turn in the window's own
// Codex thread through the app-server, with the same attendance and
// approval checks as live pushes. The turn carries a fixed notice only.
type codexThreadSink struct {
	names     journalSenderNames
	assigners workAssigners
}

// OfferRouted pushes the notice into this bridge's own thread.
func (sink codexThreadSink) OfferRouted(ctx context.Context, item routedItem, _ string, question bool) error {
	target := ownCodexThread.Load()
	if target == nil {
		return fmt.Errorf("this bridge's Codex thread is not known yet")
	}
	notifier := livesession.NewCodexAppServerNotifier(livesession.WebSocketAppServerDialer{}, *target,
		livesession.LinkedOwnerOnlySocket{}, livesession.NewProcCodexAttendance())
	sender := replydelivery.PeerID(item.SenderID)
	notice := routedNotice(item, sink.names.SenderName(sender), question)
	notice.AssignsWork = !question && sink.assigners.AssignsWork(sender)
	_, err := notifier.Offer(ctx, notice)
	return err
}

// routedNotice is the live message carrying the fixed notice.
func routedNotice(item routedItem, sender string, question bool) replydelivery.LiveMessage {
	body := "A relay message was sent to this session only. Call read_inbox to read it."
	if question {
		body = "A question for your user was sent to this session only. Call read_inbox, show it to the user as written, and answer with answer_session_question."
	}
	return replydelivery.LiveMessage{
		Message:        replydelivery.Message{ID: replydelivery.MessageID(item.ID), ConversationID: replydelivery.ConversationID(item.ConversationID), Sender: replydelivery.PeerID(item.SenderID), Replyable: true, ForSession: true},
		SenderIdentity: sender, Body: body,
	}
}
