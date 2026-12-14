package page

import (
	"net/http"
	"strings"

	"forumapp/forum"
)

const commandField = "command_id"

func (h handlers) reply(w http.ResponseWriter, r *http.Request, user forum.UserID) {
	post := forum.PostID(strings.TrimPrefix(r.PostFormValue("location"), "/u/"))
	parent := forum.CommentID(r.PostFormValue("user_location"))
	err := h.app.With(r.Context()).AddComment(user, forum.CommentCommand{
		ID: forum.CommandID(r.PostFormValue(commandField)), Post: post,
		Body: r.PostFormValue("comment"), Parent: &parent,
	})
	if err != nil {
		failure(w, err)
		return
	}
	http.Redirect(w, r, postLink(post), http.StatusSeeOther)
}

func (h handlers) postActions() http.HandlerFunc {
	actions := map[string]func(http.ResponseWriter, *http.Request, forum.UserID){
		"comment": h.comment,
		"vote":    h.vote,
	}
	return h.signedIn(func(w http.ResponseWriter, r *http.Request, user forum.UserID) {
		action := actions[r.PostFormValue("type")]
		if action == nil {
			failure(w, forum.ErrInvalidInput)
			return
		}
		action(w, r, user)
	})
}

func (h handlers) comment(w http.ResponseWriter, r *http.Request, user forum.UserID) {
	id := forum.PostID(r.PathValue("id"))
	err := h.app.With(r.Context()).AddComment(user, forum.CommentCommand{
		ID: forum.CommandID(r.PostFormValue(commandField)), Post: id,
		Body: r.PostFormValue("comment"),
	})
	if err != nil {
		failure(w, err)
		return
	}
	http.Redirect(w, r, postLink(id), http.StatusSeeOther)
}
