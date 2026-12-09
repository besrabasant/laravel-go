// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"app/internal/relay"
	"app/internal/relay/livesession"
	"app/internal/relay/providersession"
	"app/internal/relay/replydelivery"
	"context"
	"fmt"
	"time"
)

func init() { registerWindowProvider(relay.ClientClaude, claudeWindows{}) }

// claudeWindows (adapter) names a Claude Code window by its session and
// tells it about routed messages through the watch command's offer file.
type claudeWindows struct{}

// SessionKey reads the Claude Code session.
func (claudeWindows) SessionKey() providerSessionKey { return claudeSessionKey{} }

// OfferSink appends to the installation's offer file.
func (claudeWindows) OfferSink(bridge autonomousBridge) routedOfferSink {
	path, err := LiveOffersPath(bridge.installationID)
	if err != nil {
		return nil
	}
	names := pinnedSenderNames{pins: bridge.roster}
	return watchFileSink{writer: livesession.NewOwnerOnlyAppendFile(path, liveOffersMaxBytes), names: names}
}

// claudeSessionKey reads the session of the Claude Code process the bridge serves.
type claudeSessionKey struct{}

// ProviderKey returns "claude:<session-id>".
func (claudeSessionKey) ProviderKey(context.Context) (string, error) {
	directory, err := providersession.ClaudeSessionRegistryDirectory()
	if err != nil {
		return "", err
	}
	session, err := providersession.NewClaudeSessionRegistryProbe(directory).SessionOfProcess(sessionProcess())
	return "claude:" + string(session), err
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
