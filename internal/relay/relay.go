// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"errors"
)

var (
	ErrNotFound  = errors.New("relay resource not found")
	ErrForbidden = errors.New("agent cannot access this resource")
	ErrInvalid   = errors.New("invalid relay input")
	ErrConflict  = errors.New("relay resource conflicts with existing data")
	// ErrRateLimited refuses work past a budget; trying later succeeds.
	ErrRateLimited = errors.New("relay rate limit reached")
)

// Service coordinates relay operations across agent, conversation, and message stores.
type Service struct {
	agents            AgentStore
	conversations     ConversationStore
	messages          MessageStore
	keyPackages       KeyPackageStore
	memberships       MembershipStore
	notifier          MessageNotifier
	sessions          SessionStore
	requests          SessionRequestStore
	activity          ActivityObserver
	traffic           TrafficObserver
	sendBudget        SendBudgetStore
	budgetLock        BudgetLock
	registrations     SessionRegistrationBudget
	keyPackageCounter KeyPackageCounter
	// touches skips last-seen writes a session made within the touch interval.
	touches *sessionTouchThrottle
	// retention deletes delivered messages and ended sessions.
	retention RetentionStore
}

// NewRelayService constructs the application service from its storage ports.
func NewRelayService(agents AgentStore, conversations ConversationStore, messages MessageStore, keyPackages KeyPackageStore, memberships MembershipStore, notifier MessageNotifier) *Service {
	return &Service{agents: agents, conversations: conversations, messages: messages, keyPackages: keyPackages, memberships: memberships, notifier: notifier,
		touches: newSessionTouchThrottle(sessionTouchInterval)}
}
