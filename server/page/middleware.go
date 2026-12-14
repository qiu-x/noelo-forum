package page

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"time"

	"forumapp/forum"
)

// Reject overload before allocating a form or response buffer. No waiting queue.
func admit(slots chan struct{}, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			next.ServeHTTP(w, r)
		default:
			w.Header().Set("Retry-After", "1")
			http.Error(w, "Server busy", http.StatusServiceUnavailable)
		}
	})
}

func requestLimits(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		if r.Method == http.MethodPost && r.URL.Path != "/addpost" {
			r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
			if err := r.ParseForm(); err != nil {
				formError(w, err)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func parsePostForm(w http.ResponseWriter, r *http.Request) error {
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return err
	}
	const fields = 256 << 10
	if kind != "multipart/form-data" {
		r.Body = http.MaxBytesReader(w, r.Body, fields)
		return r.ParseForm()
	}
	// Keep the entire bounded form in memory: the container has no writable /tmp.
	const limit = forum.MaxImageBytes + fields
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := r.ParseMultipartForm(limit); err != nil {
		return err
	}
	remaining := fields
	for key, values := range r.PostForm {
		for _, value := range values {
			remaining -= len(key) + len(value)
		}
	}
	if remaining < 0 {
		return &http.MaxBytesError{Limit: fields}
	}
	return nil
}

func formError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		status = http.StatusRequestEntityTooLarge
	}
	http.Error(w, http.StatusText(status), status)
}

func (h handlers) signedIn(
	next func(http.ResponseWriter, *http.Request, forum.UserID),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := h.sessions.User(r)
		if user == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r, user)
	}
}
