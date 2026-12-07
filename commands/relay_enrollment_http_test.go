// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// TestEnrollmentAxiosRequestPropagatesCancellation ensures the Axios adapter preserves caller deadlines.
func TestEnrollmentAxiosRequestPropagatesCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := postEnrollmentJSON(ctx, server.URL, map[string]string{"name": "Codex"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("postEnrollmentJSON() error = %v, want context cancellation", err)
	}
}

// TestEnrollmentAxiosRequestDoesNotFollowRedirects protects one-time approval secrets from redirect targets.
func TestEnrollmentAxiosRequestDoesNotFollowRedirects(t *testing.T) {
	var targetRequests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { targetRequests.Add(1) }))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		http.Redirect(w, request, target.URL, http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	_, err := postEnrollmentJSON(context.Background(), origin.URL, map[string]string{"device_code": "secret"})
	if err == nil || targetRequests.Load() != 0 {
		t.Fatalf("redirect result = (%v, %d target requests), want error and no forwarded request", err, targetRequests.Load())
	}
}
