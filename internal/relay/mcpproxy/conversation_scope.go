// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/replydelivery"
)

// errOutsideConversation is returned for any read, send, or acknowledgement
// that targets a conversation other than the one the reply turn was woken for.
var errOutsideConversation = errors.New("this reply turn may only read and post in the conversation it was started for")

// errConversationNotDirect refuses a send once the local MLS group is no
// longer exactly this agent and the peer the reply turn answers.
var errConversationNotDirect = errors.New("this reply turn may only post while the conversation is direct with its sender")

// messageConversationLookup finds the conversation of a pending inbox
// message. It returns an error when the message is not pending for this
// agent, which the scope treats as outside the conversation. Adapter: a raw
// relay read_inbox ([relayInboxLookup]).
type messageConversationLookup interface {
	ConversationOf(ctx context.Context, messageID int64) (replydelivery.ConversationID, error)
}

// conversationScope is the policy of a reply-turn child bridge limited to
// one relay conversation. Each listed tool has a guard; a tool without one
// is neither listed nor callable.
type conversationScope struct {
	conversation replydelivery.ConversationID
	peer         replydelivery.PeerID
	lookup       messageConversationLookup
	membership   replydelivery.ConversationMembership
}

// newConversationScope builds the scope the options name; a zero
// conversation means the bridge is not scoped.
func newConversationScope(options SecureBridgeOptions, lookup messageConversationLookup, membership replydelivery.ConversationMembership) conversationScope {
	return conversationScope{conversation: options.OnlyConversation, peer: options.OnlyPeer, lookup: lookup, membership: membership}
}

// scopedToolGuard checks, and may canonicalize, the arguments of one tool
// call before the bridge handles it.
type scopedToolGuard func(scope conversationScope, ctx context.Context, params *mcp.CallToolParamsRaw) error

// scopedToolGuards are the only tools a scoped bridge serves; they match
// [autonomousRelayTools]. Strategy per tool: identity and inbox reads need
// no argument check (the inbox is filtered afterwards), history reads must
// name the scoped conversation, sends must also find it still direct with
// the peer in the local MLS roster, and acknowledgements must name a
// pending message in it.
var scopedToolGuards = map[string]scopedToolGuard{
	"who_am_i":            allowWithoutCheck,
	"read_inbox":          allowWithoutCheck,
	"read_conversation":   conversationScope.requireConversationArgument,
	"send_message":        conversationScope.requireDirectConversationArgument,
	"acknowledge_message": conversationScope.requireMessageInConversation,
}

// permitsTool reports whether the scoped bridge serves the tool at all.
func (scope conversationScope) permitsTool(name string) bool {
	_, permitted := scopedToolGuards[name]
	return permitted
}

// authorize runs the tool's guard, refusing tools without one.
func (scope conversationScope) authorize(ctx context.Context, params *mcp.CallToolParamsRaw) error {
	guard, permitted := scopedToolGuards[params.Name]
	if !permitted {
		return fmt.Errorf("tool %q is not available to a reply turn", params.Name)
	}
	return guard(scope, ctx, params)
}

// allowWithoutCheck is the guard of tools whose arguments cannot reach
// another conversation.
func allowWithoutCheck(conversationScope, context.Context, *mcp.CallToolParamsRaw) error {
	return nil
}

// requireConversationArgument accepts only the scoped conversation_id.
func (scope conversationScope) requireConversationArgument(_ context.Context, params *mcp.CallToolParamsRaw) error {
	id, err := canonicalIDArgument(params, "conversation_id")
	if err != nil {
		return err
	}
	return scope.requireConversation(replydelivery.ConversationID(id))
}

// requireDirectConversationArgument accepts only the scoped conversation,
// and only while its local MLS group is exactly this agent and the peer. A
// roster error refuses the send.
func (scope conversationScope) requireDirectConversationArgument(ctx context.Context, params *mcp.CallToolParamsRaw) error {
	if err := scope.requireConversationArgument(ctx, params); err != nil {
		return err
	}
	direct, err := scope.membership.IsDirectWith(ctx, scope.conversation, scope.peer)
	if err != nil || !direct {
		return errConversationNotDirect
	}
	return nil
}

// requireMessageInConversation accepts only a pending message of the scoped
// conversation, because acknowledge_message names no conversation itself.
func (scope conversationScope) requireMessageInConversation(ctx context.Context, params *mcp.CallToolParamsRaw) error {
	id, err := canonicalIDArgument(params, "message_id")
	if err != nil {
		return err
	}
	conversation, err := scope.lookup.ConversationOf(ctx, id)
	if err != nil {
		return fmt.Errorf("%w: %w", errOutsideConversation, err)
	}
	return scope.requireConversation(conversation)
}

// requireConversation compares a conversation with the scope.
func (scope conversationScope) requireConversation(conversation replydelivery.ConversationID) error {
	if conversation != scope.conversation {
		return errOutsideConversation
	}
	return nil
}

// visibleMessages keeps the inbox messages of the scoped conversation. The
// bridge has already applied MLS lifecycle records of every conversation,
// as it must to keep group state current; only their visibility is limited.
func (scope conversationScope) visibleMessages(messages []any) []any {
	kept := make([]any, 0, len(messages))
	for _, raw := range messages {
		message, _ := raw.(map[string]any)
		if id, ok := jsonInteger(message["conversation_id"]); ok && replydelivery.ConversationID(id) == scope.conversation {
			kept = append(kept, raw)
		}
	}
	return kept
}
