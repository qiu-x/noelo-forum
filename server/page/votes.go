package page

import (
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"forumapp/forum"
)

type voteForm struct {
	PostLink  string
	ReturnTo  string
	Score     int64
	Direction string
}

func voteSign(direction forum.VoteDirection) string {
	return [...]string{forum.VoteNone: "0", forum.VoteUp: "+", forum.VoteDown: "-"}[direction]
}

func (h handlers) vote(w http.ResponseWriter, r *http.Request, user forum.UserID) {
	direction, err := forum.ParseVote(r.PostFormValue("vote_type"))
	if err != nil {
		failure(w, err)
		return
	}
	id := forum.PostID(r.PathValue("id"))
	systems := h.app.With(r.Context())
	if err := systems.SetPostVote(user, id, direction); err != nil {
		failure(w, err)
		return
	}
	if r.Header.Get("Accept") != "text/plain" {
		target := r.PostFormValue("return_to")
		period, top := strings.CutPrefix(target, "/top?range=")
		tag, tagged := strings.CutPrefix(target, "/tag/")
		list := target == "/active" || target == "/news" || strings.HasPrefix(target, "/u/") ||
			tagged && slices.Contains(forum.PublicTags(), tag) ||
			top && forum.TopPeriod(period).Days() != 0
		if !list {
			target = postLink(id)
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	totals, err := systems.PostEngagement(id, user)
	if err != nil {
		failure(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Vote-Direction", voteSign(totals.ViewerVote))
	if _, err := io.WriteString(w, strconv.FormatInt(totals.Score(), 10)); err != nil {
		slog.Warn("send vote score", slog.Any("error", err))
	}
}
