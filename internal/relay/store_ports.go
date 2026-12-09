// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"time"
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
