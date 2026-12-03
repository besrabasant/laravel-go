package docs

import (
	"embed"
	"errors"
	"io/fs"
	"path"
	"strings"
)

//go:embed *.md
var content embed.FS

type Page struct {
	Slug    string
	Title   string
	Summary string
}

var ErrPageNotFound = errors.New("documentation page not found")

func Pages() ([]Page, error) {
	files, err := fs.Glob(content, "*.md")
	if err != nil {
		return nil, err
	}

	pages := make([]Page, 0, len(files))
	for _, file := range files {
		markdown, err := fs.ReadFile(content, file)
		if err != nil {
			return nil, err
		}

		page := Page{Slug: strings.TrimSuffix(file, ".md")}
		for _, line := range strings.Split(string(markdown), "\n") {
			line = strings.TrimSpace(line)
			if page.Title == "" && strings.HasPrefix(line, "# ") {
				page.Title = strings.TrimSpace(strings.TrimPrefix(line, "# "))
				continue
			}
			if page.Title != "" && line != "" {
				page.Summary = line
				break
			}
		}
		pages = append(pages, page)
	}

	return pages, nil
}

func Read(slug string) ([]byte, error) {
	if !fs.ValidPath(slug) || path.Ext(slug) != "" || strings.Contains(slug, "/") {
		return nil, ErrPageNotFound
	}

	markdown, err := fs.ReadFile(content, slug+".md")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrPageNotFound
	}
	return markdown, err
}
