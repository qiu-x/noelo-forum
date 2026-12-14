package page

import (
	"net/http"
	"net/url"
	"time"

	"forumapp/forum"
)

type article struct {
	forum.Media
	Detail       bool
	Title        string
	Text         string
	Author       string
	CreationDate string
	Tags         []string
	Vote         voteForm
}

type postListPage struct {
	Tag   string
	Posts []article
}

type profile struct {
	Username           string
	LogoutButtonActive bool
	TextPosts          []article
}

func (a article) LinkHost() string {
	u, _ := url.Parse(a.Link) // Only validated HTTP(S) URLs reach the renderer.
	return u.Host
}

func postLink(id forum.PostID) string { return "/u/" + url.PathEscape(string(id)) }

func articles(posts []forum.PostSummary, returnTo string) []article {
	items := make([]article, len(posts))
	for i, p := range posts {
		items[i] = article{Title: p.Title, Tags: p.Tags, Author: forum.UserNameFromID(p.AuthorID),
			CreationDate: p.CreatedAt.Format(time.DateOnly), Media: p.Media,
			Vote: voteForm{PostLink: postLink(p.ID), ReturnTo: returnTo,
				Score: p.Score(), Direction: voteSign(p.ViewerVote)}}
	}
	return items
}

func (h handlers) postList(render view[postListPage], query forum.PostQuery) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		posts, err := h.app.With(r.Context()).ListSummaries(query, h.sessions.User(r))
		if err != nil {
			failure(w, err)
			return
		}
		render(w, r, postListPage{Tag: query.Tag, Posts: articles(posts, r.URL.Path)})
	}
}

func (h handlers) profile(w http.ResponseWriter, r *http.Request) {
	user := forum.NewUserID(r.PathValue("id"))
	viewer := h.sessions.User(r)
	posts, err := h.app.With(r.Context()).Profile(user, viewer)
	if err != nil {
		failure(w, err)
		return
	}
	h.profilePage(w, r, profile{Username: forum.UserNameFromID(user),
		LogoutButtonActive: viewer == user, TextPosts: articles(posts, r.URL.EscapedPath())})
}
