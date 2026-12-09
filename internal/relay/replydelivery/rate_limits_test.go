// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "testing"

// TestRateLimitsDefaultToTenPerHour keeps the production budgets.
func TestRateLimitsDefaultToTenPerHour(t *testing.T) {
	limits := PeerRateLimits{}.effective()
	if limits != (PeerRateLimits{ForkedTurns: 10, LiveOffers: 10, FullTurns: 10}) {
		t.Fatalf("default limits = %+v", limits)
	}
}

// TestTestRateLimitsAreTenTimesAndBounded raises every budget to 100 and
// never past it.
func TestTestRateLimitsAreTenTimesAndBounded(t *testing.T) {
	if limits := TestPeerRateLimits().effective(); limits != (PeerRateLimits{ForkedTurns: 100, LiveOffers: 100, FullTurns: 100}) {
		t.Fatalf("test limits = %+v", limits)
	}
	if limits := (PeerRateLimits{LiveOffers: 1_000_000}).effective(); limits.LiveOffers != TestRateLimitPerPeerPerHour {
		t.Fatalf("unbounded live offers = %d", limits.LiveOffers)
	}
}

// TestDeliveryUsesTheConfiguredBudget lets the eleventh offer through only
// with the test budgets.
func TestDeliveryUsesTheConfiguredBudget(t *testing.T) {
	for _, tc := range []struct {
		limits PeerRateLimits
		want   int
	}{{PeerRateLimits{}, 10}, {TestPeerRateLimits(), 100}} {
		harness := newDeliveryHarness()
		ports := harness.ports()
		ports.RateLimits = tc.limits
		delivery, err := NewReplyDelivery(ports)
		if err != nil {
			t.Fatal(err)
		}
		if got := delivery.liveBudget.limit; got != tc.want {
			t.Fatalf("live budget = %d, want %d", got, tc.want)
		}
	}
}
