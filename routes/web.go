package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	docsHandler "app/handlers/docs"
	"app/handlers/relaydashboard"
	"app/handlers/welcome"
	"app/services"
)

func Web(route *routing.Router, cfg *config.Config) {
	if cfg.App.Env == config.Local || cfg.App.Env == config.Testing {
		route.Get("/", welcome.ShowWithDashboard)
		route.Get("/relay", relaydashboard.Show).Middleware(web.MiddlewareFunc(relaydashboard.LoopbackOnly))
	} else {
		route.Get("/", welcome.Show)
	}
	route.Get("/docs", docsHandler.Index)
	route.Get("/docs/{page}", docsHandler.Show)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

func Bare(route *routing.Router, cfg *config.Config) {
	route.Handle("/mcp", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		services.From(r.Context()).MCP.ServeHTTP(w, r)
	}))
}
