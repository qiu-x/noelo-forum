package page

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"log/slog"
	"net/http"

	"forumapp/forum"
	"forumapp/internal/assert"
	"forumapp/session"
)

//go:embed templates/*
var templates embed.FS

// Buffer before sending headers so failed renders never produce a partial 200.
type renderBuffer struct {
	data       bytes.Buffer
	limitBytes int
}

var errRenderSize = errors.New("render exceeded byte budget")

func (b *renderBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limitBytes-b.data.Len() {
		return 0, errRenderSize
	}
	return b.data.Write(p)
}

func (b *renderBuffer) send(w http.ResponseWriter, contentType string) {
	w.Header().Set("Content-Type", contentType)
	if _, err := b.data.WriteTo(w); err != nil {
		slog.Warn("send response", slog.Any("error", err))
	}
}

type view[T any] func(http.ResponseWriter, *http.Request, T)

func (render view[T]) blank(w http.ResponseWriter, r *http.Request) {
	var empty T
	render(w, r, empty)
}

type layout[T any] struct {
	PageName   string
	Username   string
	IsLoggedIn bool
	Content    T
}

func bind[T any](sessions *session.Sessions, name string, partials ...string) view[T] {
	files := []string{"templates/page.template", "templates/" + name + ".template"}
	for _, partial := range partials {
		files = append(files, "templates/"+partial+".template")
	}
	t := template.Must(template.ParseFS(templates, files...))
	limitBytes := 2 << 20
	if name == "textpost" {
		// Up to 500 escaped 8 KiB bodies plus reply forms and the original post.
		limitBytes = 32 << 20
	}
	return func(w http.ResponseWriter, r *http.Request, content T) {
		user := sessions.User(r)
		page := layout[T]{
			PageName: name, Username: forum.UserNameFromID(user), IsLoggedIn: user != "",
			Content: content,
		}
		buf := renderBuffer{limitBytes: limitBytes}
		if err := t.Execute(&buf, page); err != nil {
			assert.Check(r.Context(), false, "page data matches template: "+name+": "+err.Error())
			http.Error(w, "Could not render page", http.StatusInternalServerError)
			return
		}
		buf.send(w, "text/html; charset=utf-8")
	}
}

func failure(w http.ResponseWriter, err error) {
	status := http.StatusServiceUnavailable
	switch {
	case errors.Is(err, forum.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, forum.ErrInvalidInput):
		status = http.StatusBadRequest
	case errors.Is(err, forum.ErrNotAdmin):
		status = http.StatusForbidden
	case errors.Is(err, forum.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, assert.ErrInvariant):
		// The assertion already logged the invariant that failed.
		status = http.StatusInternalServerError
	default:
		slog.Error("forum request failed", slog.Any("error", err))
	}
	http.Error(w, http.StatusText(status), status)
}
