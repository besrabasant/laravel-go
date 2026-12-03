package docs

import (
	"html/template"
	"strings"

	"github.com/yuin/goldmark"
	"go.laravel.com/web"

	doccontent "app/docs"
)

type Page struct {
	Title   string
	Summary string
	Slug    string
}

type ViewData struct {
	Title   string
	Pages   []Page
	Content template.HTML
}

func Index(r *web.Request) *web.Response {
	return show(r, "overview")
}

func Show(r *web.Request) *web.Response {
	return show(r, r.PathValue("page"))
}

func show(r *web.Request, slug string) *web.Response {
	markdown, err := doccontent.Read(slug)
	if err != nil {
		return web.Abort(404)
	}

	pages, err := doccontent.Pages()
	if err != nil {
		return web.Fail(err)
	}

	var rendered strings.Builder
	if err := goldmark.Convert(markdown, &rendered); err != nil {
		return web.Fail(err)
	}

	title := "Documentation"
	for _, page := range pages {
		if page.Slug == slug {
			title = page.Title
			break
		}
	}

	navigation := make([]Page, 0, len(pages))
	for _, page := range pages {
		navigation = append(navigation, Page{
			Title:   page.Title,
			Summary: page.Summary,
			Slug:    page.Slug,
		})
	}

	return web.View("docs", ViewData{
		Title:   title,
		Pages:   navigation,
		Content: template.HTML(rendered.String()),
	})
}
