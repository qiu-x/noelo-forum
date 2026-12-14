package page

import (
	"net/http"
	"time"

	"forumapp/forum"
)

const maxCommentDepth = 5

type threadPage struct {
	CommandID     forum.CommandID
	Article       article
	Comments      []commentView
	ShownComments int
	MoreComments  bool
}

type commentView struct {
	CommandID    forum.CommandID
	Author       string
	CreationDate string
	Location     string
	UserLocation string
	Text         string
	Replies      []commentView
}

func (h handlers) thread(w http.ResponseWriter, r *http.Request) {
	id := forum.PostID(r.PathValue("id"))
	d, err := h.app.With(r.Context()).Thread(id, h.sessions.User(r))
	if err != nil {
		failure(w, err)
		return
	}
	link := postLink(id)
	page := threadPage{
		CommandID: h.app.NewCommandID(),
		Article: article{
			Title: d.Title, Text: d.Body, Tags: d.Tags, Author: forum.UserNameFromID(d.AuthorID),
			CreationDate: d.CreatedAt.Format(time.DateOnly), Detail: true, Media: d.Media,
			Vote: voteForm{PostLink: link, Score: d.Score(),
				Direction: voteSign(d.ViewerVote)},
		},
		ShownComments: len(d.Replies), MoreComments: d.Truncated}
	// Replies arrive in depth-first order. Keep deeper replies at the last visible level.
	levels := [maxCommentDepth + 1]*[]commentView{&page.Comments}
	for _, c := range d.Replies {
		siblings := levels[min(c.Depth, maxCommentDepth)]
		*siblings = append(*siblings, commentView{
			Author: forum.UserNameFromID(c.AuthorID), Text: c.Body,
			CommandID: h.app.NewCommandID(),
			Location:  link, UserLocation: string(c.ID),
			CreationDate: c.CreatedAt.Format(time.DateOnly),
		})
		if c.Depth < maxCommentDepth {
			levels[c.Depth+1] = &(*siblings)[len(*siblings)-1].Replies
		}
	}
	h.threadPage(w, r, page)
}

func (h handlers) commentLink(w http.ResponseWriter, r *http.Request) {
	id := forum.CommentID(r.PathValue("id"))
	c, err := h.app.With(r.Context()).GetComment(id)
	if err != nil {
		failure(w, err)
		return
	}
	http.Redirect(w, r, postLink(c.PostID)+"#"+string(c.ID), http.StatusSeeOther)
}
