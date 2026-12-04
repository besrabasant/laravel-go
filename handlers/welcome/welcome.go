package welcome

import (
	laravel "go.laravel.com"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func Show(r *web.Request) *web.Response {
	return show(r, false)
}

func ShowWithDashboard(r *web.Request) *web.Response {
	return show(r, true)
}

func show(r *web.Request, dashboardAvailable bool) *web.Response {
	return inertia.Render("Welcome", inertia.Props{
		"laravelVersion":     laravel.Version,
		"dashboardAvailable": dashboardAvailable,
	})
}
