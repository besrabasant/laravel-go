package routes

import (
	"net/http"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/services"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Middleware(middleware.ThrottlePerMinute(60)).Group(func(route *routing.Router) {
		route.Get("/version", version)
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			services.From(r.Context()).Enrollment.ServeHTTP(w, r)
		})
		route.Handle("POST /agent-enrollments", handler)
		route.Handle("POST /agent-enrollments/status", handler)
	})
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
