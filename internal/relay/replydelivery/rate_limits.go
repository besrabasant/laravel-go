// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

// TestRateLimitPerPeerPerHour is the raised budget of the explicit test
// setting: ten times each default, and also the highest any budget may be,
// so no setting removes the limits.
const TestRateLimitPerPeerPerHour = 100

// PeerRateLimits are the per-peer hourly budgets of the delivery core. A
// zero field means that budget's default.
type PeerRateLimits struct {
	// ForkedTurns bounds forked working-session turns.
	ForkedTurns int
	// LiveOffers bounds offers into the open session.
	LiveOffers int
	// FullTurns bounds full background turns.
	FullTurns int
}

// TestPeerRateLimits raises every budget to [TestRateLimitPerPeerPerHour],
// for exercising delivery in tests and development only.
func TestPeerRateLimits() PeerRateLimits {
	return PeerRateLimits{
		ForkedTurns: TestRateLimitPerPeerPerHour, LiveOffers: TestRateLimitPerPeerPerHour,
		FullTurns: TestRateLimitPerPeerPerHour,
	}
}

// effective fills defaults and caps each budget at the test budget.
func (limits PeerRateLimits) effective() PeerRateLimits {
	return PeerRateLimits{
		ForkedTurns: boundedBudget(limits.ForkedTurns, MaxForkedTurnsPerPeerPerHour),
		LiveOffers:  boundedBudget(limits.LiveOffers, MaxLiveOffersPerPeerPerHour),
		FullTurns:   boundedBudget(limits.FullTurns, MaxFullTurnsPerPeerPerHour),
	}
}

// boundedBudget returns fallback for a non-positive value, else the value
// capped at [TestRateLimitPerPeerPerHour].
func boundedBudget(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return min(value, TestRateLimitPerPeerPerHour)
}
