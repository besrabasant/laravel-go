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

type Services struct {
	Relay      *relay.Service
	MCP        http.Handler
	Enrollment *relay.EnrollmentService
}

func New(_ *config.Env, _ *laravel.App) Services {
	store := sqlstore.New()
	relayService := relay.New(store, store, store, store, store)
	enrollmentService := relay.NewEnrollmentService(store)
	return Services{
		Relay:      relayService,
		MCP:        mcpserver.New(relayService),
		Enrollment: enrollmentService,
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
