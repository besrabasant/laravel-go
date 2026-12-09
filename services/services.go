// SPDX-License-Identifier: MIT
// Version: 1.0.0

package services

import (
	"context"
	"fmt"
	"net/http"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/internal/relay"
	"app/internal/relay/livecounts"
	"app/internal/relay/mcpserver"
	"app/internal/relay/sqlstore"
	"app/internal/relay/wake"
)

// Services contains application-wide relay services provided to request contexts.
type Services struct {
	Relay *relay.Service
	MCP   http.Handler
	// SocketIO accepts authenticated inbox wake subscriptions.
	SocketIO   http.Handler
	Enrollment *relay.EnrollmentService
	// LiveCounts pushes the dashboard's pending counts; it observes this
	// process's relay mutations only.
	LiveCounts *livecounts.Broker
}

// NewApplicationServices builds the relay service and its infrastructure adapters.
func NewApplicationServices(env *config.Env, app *laravel.App) Services {
	store := sqlstore.NewSQLStore()
	appContext := app.Context(context.Background())
	wakeHub := newWakeHub(appContext, env)
	liveCounts := livecounts.NewLiveCountsBroker(appContext, store, livecounts.NewSystemClock())
	relayService := newRelayService(store, wakeHub, liveCounts)
	wakeHub.SetAuthenticator(relayService)
	enrollmentService := relay.NewEnrollmentService(store).UseActivityObserver(liveCounts)
	return Services{
		Relay:      relayService,
		MCP:        mcpserver.NewMCPServer(relayService),
		SocketIO:   wakeHub.Handler(),
		Enrollment: enrollmentService,
		LiveCounts: liveCounts,
	}
}

// newWakeHub builds the Socket.IO inbox wake hub; a bad Redis URL stops boot.
func newWakeHub(ctx context.Context, env *config.Env) *wake.SocketIOHub {
	wakeHub, err := wake.NewSocketIOHub(ctx, env.String("SOCKETIO_REDIS_URL", ""))
	if err != nil {
		panic(fmt.Errorf("configure relay Socket.IO wake hub: %w", err))
	}
	return wakeHub
}

// newRelayService wires the relay core to the SQL store, the wake hub and the
// live counts observer.
func newRelayService(store *sqlstore.Store, notifier relay.MessageNotifier, observer relay.ActivityObserver) *relay.Service {
	return relay.NewRelayService(store, store, store, store, store, notifier).
		UseSessions(store).UseSessionRequests(store).UseActivityObserver(observer).UseSendBudget(store).UseKeyPackageCounter(store).
		UseSessionRegistrationBudget(store).UseBudgetLock(store)
}

// From returns the application services bound to ctx.
func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
