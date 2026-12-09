// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package relaycounts streams the local dashboard's live pending counts as
// server-sent events. Like the dashboard, its route exists only in local and
// testing environments and only answers loopback clients.
package relaycounts

import (
	"context"
	"io"
	"time"

	"go.laravel.com/web"

	"app/internal/relay/livecounts"
	"app/services"
)

// KeepAliveInterval is how often an SSE comment keeps idle proxies and the
// browser from dropping the stream.
const KeepAliveInterval = 25 * time.Second

// countsSource is the part of the broker the stream needs.
type countsSource interface {
	Subscribe(ctx context.Context) (*livecounts.Subscription, error)
}

// Show streams `event: counts` with the current snapshot, then one event per
// change, until the client disconnects. The browser's EventSource reconnects
// three seconds after a drop and receives a fresh snapshot.
func Show(r *web.Request) *web.Response {
	ctx := r.Context()
	source := services.From(ctx).LiveCounts
	res := web.Stream(func(w io.Writer) error { return streamCounts(ctx, source, w) })
	res.Header.Set("Content-Type", "text/event-stream")
	res.Header.Set("Cache-Control", "no-cache")
	res.Header.Set("X-Accel-Buffering", "no")
	return res
}

// streamCounts subscribes for the life of the stream. Subscribing here, not
// in Show, ties the subscription to the body actually being sent.
func streamCounts(ctx context.Context, source countsSource, w io.Writer) error {
	subscription, err := source.Subscribe(ctx)
	if err != nil {
		return err
	}
	defer subscription.Close()
	return newCountsEventStream(w, KeepAliveInterval).Run(ctx, subscription.Updates())
}
