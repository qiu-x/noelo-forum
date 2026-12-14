package page

import (
	"log/slog"
	"net/http"

	"forumapp/forum"
)

func (h handlers) image(preview bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := forum.PostID(r.PathValue("id"))
		data, err := h.app.With(r.Context()).PostImage(id, preview)
		if err != nil {
			failure(w, err)
			return
		}
		w.Header().Set("Content-Type", http.DetectContentType(data))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=300")
		if _, err := w.Write(data); err != nil {
			slog.Warn("send post image", slog.Any("error", err))
		}
	}
}
