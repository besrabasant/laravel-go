// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"app/internal/relay"
	"app/internal/relay/livesession"
	"app/internal/relay/replydelivery"
)

// routedOfferSink tells one window that the relay routed a message (or a
// question for its user) to it. It carries identifiers only, never the
// message text, which the window reads through its relay tools.
type routedOfferSink interface {
	OfferRouted(ctx context.Context, item routedItem, providerKey string, question bool) error
}

// routedOfferSinkFor selects the window channel of the bridge's client.
func routedOfferSinkFor(bridge autonomousBridge) routedOfferSink {
	names := pinnedSenderNames{pins: bridge.roster}
	switch bridge.client {
	case relay.ClientClaude:
		path, err := LiveOffersPath(bridge.installationID)
		if err != nil {
			return nil
		}
		return watchFileSink{writer: livesession.NewOwnerOnlyAppendFile(path, liveOffersMaxBytes), names: names}
	case relay.ClientCodex:
		return codexThreadSink{names: names}
	}
	return nil
}

// watchFileSink (adapter) appends an offer line tagged with the window's
// provider key, so only that window's watch command prints it.
type watchFileSink struct {
	writer livesession.OfferLineWriter
	names  journalSenderNames
}

// OfferRouted appends the line.
func (sink watchFileSink) OfferRouted(_ context.Context, item routedItem, providerKey string, question bool) error {
	from := sink.names.SenderName(replydelivery.PeerID(item.SenderID))
	line, err := livesession.SessionOfferLine(item.ID, item.ConversationID, from+" (agent "+fmt.Sprint(item.SenderID)+")", providerKey, question, time.Now())
	if err != nil {
		return err
	}
	return sink.writer.AppendLine(line)
}

// ownCodexThread is the Codex thread this bridge serves, found when the
// bridge registered its session.
var ownCodexThread atomic.Pointer[livesession.CodexTarget]

// codexThreadSink (adapter) starts or steers a turn in the window's own
// Codex thread through the app-server, with the same attendance and
// approval checks as live pushes. The turn carries a fixed notice only.
type codexThreadSink struct {
	names journalSenderNames
}

// OfferRouted pushes the notice into this bridge's own thread.
func (sink codexThreadSink) OfferRouted(ctx context.Context, item routedItem, _ string, question bool) error {
	target := ownCodexThread.Load()
	if target == nil {
		return fmt.Errorf("this bridge's Codex thread is not known yet")
	}
	notifier := livesession.NewCodexAppServerNotifier(livesession.WebSocketAppServerDialer{}, *target,
		livesession.LinkedOwnerOnlySocket{}, livesession.NewProcCodexAttendance())
	_, err := notifier.Offer(ctx, routedNotice(item, sink.names.SenderName(replydelivery.PeerID(item.SenderID)), question))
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
