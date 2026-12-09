// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package relaytraffic streams the relay's message traffic to the local
// dashboard as server-sent events, as it happens. Like the dashboard, its
// route exists only in local and testing environments and only answers
// loopback clients.
package relaytraffic

import (
	"context"
	"io"
	"time"

	"go.laravel.com/web"

	"app/internal/relay/livetraffic"
	"app/services"
)

// KeepAliveInterval is how often an SSE comment keeps idle proxies and the
// browser from dropping the stream.
const KeepAliveInterval = 25 * time.Second

// trafficSource is the part of the live traffic hub the stream needs.
type trafficSource interface {
	Subscribe(ctx context.Context) (*livetraffic.Subscription, error)
}

// Show streams one `routed` or `acknowledged` event per committed send or
// acknowledgement until the client disconnects. Nothing is replayed: after
// a reconnect the page sees only later traffic.
func Show(r *web.Request) *web.Response {
	ctx := r.Context()
	source := services.From(ctx).LiveTraffic
	res := web.Stream(func(w io.Writer) error { return streamTraffic(ctx, source, w) })
	res.Header.Set("Content-Type", "text/event-stream")
	res.Header.Set("Cache-Control", "no-cache")
	res.Header.Set("X-Accel-Buffering", "no")
	return res
}

// streamTraffic subscribes for the life of the stream. Subscribing here, not
// in Show, ties the subscription to the body actually being sent.
func streamTraffic(ctx context.Context, source trafficSource, w io.Writer) error {
	subscription, err := source.Subscribe(ctx)
	if err != nil {
		return err
	}
	defer subscription.Close()
	return newTrafficEventStream(w, KeepAliveInterval).Run(ctx, subscription.Events())
}
