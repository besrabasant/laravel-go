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
}

// NewApplicationServices builds the relay service and its infrastructure adapters.
func NewApplicationServices(env *config.Env, app *laravel.App) Services {
	store := sqlstore.NewSQLStore()
	wakeHub, err := wake.NewSocketIOHub(app.Context(context.Background()), env.String("SOCKETIO_REDIS_URL", ""))
	if err != nil {
		panic(fmt.Errorf("configure relay Socket.IO wake hub: %w", err))
	}
	relayService := relay.NewRelayService(store, store, store, store, store, wakeHub).UseSessions(store).UseSessionRequests(store)
	wakeHub.SetAuthenticator(relayService)
	enrollmentService := relay.NewEnrollmentService(store)
	return Services{
		Relay:      relayService,
		MCP:        mcpserver.NewMCPServer(relayService),
		SocketIO:   wakeHub.Handler(),
		Enrollment: enrollmentService,
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
