// SPDX-License-Identifier: MIT
// Version: 1.0.0

package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	docsHandler "app/handlers/docs"
	"app/handlers/relaycounts"
	"app/handlers/relaydashboard"
	"app/handlers/relayenrollments"
	"app/handlers/relaytraffic"
	"app/handlers/welcome"
	"app/services"
)

// Web registers browser-facing application pages and the not-found fallback.
func Web(route *routing.Router, cfg *config.Config) {
	if cfg.App.Env == config.Local || cfg.App.Env == config.Testing {
		route.Get("/", welcome.ShowWithDashboard)
		localRelayRoutes(route)
	} else {
		route.Get("/", welcome.Show)
	}
	route.Get("/docs", docsHandler.Index)
	route.Get("/docs/{page}", docsHandler.Show)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

// localRelayRoutes registers the unauthenticated local relay pages, which
// answer loopback clients only.
func localRelayRoutes(route *routing.Router) {
	loopback := web.MiddlewareFunc(relaydashboard.LoopbackOnly)
	route.Get("/relay", relaydashboard.Show).Middleware(loopback)
	// The counts stream stays open, so it has no handler timeout.
	route.Get("/relay/counts/stream", relaycounts.Show).Middleware(loopback).Timeout(0)
	route.Get("/relay/traffic/stream", relaytraffic.Show).Middleware(loopback).Timeout(0)
	route.Get("/relay/enrollments", relayenrollments.Show).Middleware(loopback)
	route.Post("/relay/enrollments/approve", relayenrollments.Approve).Middleware(loopback)
	route.Post("/relay/enrollments/reject", relayenrollments.Reject).Middleware(loopback)
}

// Bare registers protocol endpoints that must bypass the web middleware stack.
func Bare(route *routing.Router, cfg *config.Config) {
	route.Handle("/mcp", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		services.From(r.Context()).MCP.ServeHTTP(w, r)
	}))
	route.Handle("/socket.io/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		services.From(r.Context()).SocketIO.ServeHTTP(w, r)
	}))
}
