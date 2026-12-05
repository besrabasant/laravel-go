// SPDX-License-Identifier: MIT
// Version: 1.0.0

package services

import (
	"context"
	"net/http"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/internal/relay"
	"app/internal/relay/mcpserver"
	"app/internal/relay/sqlstore"
)

// Services contains application-wide relay services provided to request contexts.
type Services struct {
	Relay      *relay.Service
	MCP        http.Handler
	Enrollment *relay.EnrollmentService
}

// NewApplicationServices builds the relay service and its infrastructure adapters.
func NewApplicationServices(_ *config.Env, _ *laravel.App) Services {
	store := sqlstore.NewSQLStore()
	relayService := relay.NewRelayService(store, store, store, store, store)
	enrollmentService := relay.NewEnrollmentService(store)
	return Services{
		Relay:      relayService,
		MCP:        mcpserver.NewMCPServer(relayService),
		Enrollment: enrollmentService,
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
