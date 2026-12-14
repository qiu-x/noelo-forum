package page

import (
	"cmp"
	"net/http"

	"forumapp/forum"
)

type topPage struct {
	Period forum.TopPeriod
	Posts  []article
}

func (h handlers) top(w http.ResponseWriter, r *http.Request) {
	period := forum.TopPeriod(cmp.Or(r.URL.Query().Get("range"), "week"))
	posts, err := h.app.With(r.Context()).Top(period, h.sessions.User(r))
	if err != nil {
		failure(w, err)
		return
	}
	h.topPage(w, r, topPage{Period: period, Posts: articles(posts, "/top?range="+string(period))})
}
