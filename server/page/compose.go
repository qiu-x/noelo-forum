package page

import (
	"cmp"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"forumapp/forum"
)

type postForm struct {
	CommandID                 forum.CommandID
	AddPostError, Title, Text string
	Type, Link                string
	CanPublishNews, News      bool
	Tags, Selected            []string
}

func (f postForm) Checked(tag string) bool {
	return slices.Contains(f.Selected, tag)
}

func (h handlers) newPost(w http.ResponseWriter, r *http.Request, user forum.UserID) {
	h.showPostForm(w, r, user, postForm{Type: "regular"})
}

func (h handlers) showPostForm(
	w http.ResponseWriter, r *http.Request, user forum.UserID, f postForm,
) {
	admin, err := h.app.With(r.Context()).IsAdmin(user)
	if err != nil {
		failure(w, err)
		return
	}
	f.CommandID = h.app.NewCommandID()
	f.CanPublishNews = admin
	f.Tags = forum.PublicTags()
	h.postPage(w, r, f)
}

func (h handlers) publish(w http.ResponseWriter, r *http.Request, user forum.UserID) {
	if err := parsePostForm(w, r); err != nil {
		formError(w, err)
		return
	}
	f := postForm{
		Type:  cmp.Or(r.PostFormValue("post_type"), "regular"),
		Title: r.PostFormValue("title"), Text: r.PostFormValue("text"),
		Link: strings.TrimSpace(r.PostFormValue("link")), Selected: r.PostForm["tag"],
		News: r.PostFormValue("news") == "on",
	}
	draft := forum.PostDraft{Title: f.Title, Body: f.Text}
	target := "/active"
	if f.News {
		draft.Tags = []string{forum.NewsTag}
		target = "/news"
	} else {
		tags, err := forum.ParseTags(f.Selected)
		if err != nil {
			failure(w, err)
			return
		}
		draft.Tags = tags
	}
	err := f.attach(r, &draft)
	if err == nil {
		command := forum.CommandID(r.PostFormValue(commandField))
		err = h.app.With(r.Context()).CreatePost(user, command, draft)
	}
	if err == nil {
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	if errors.Is(err, forum.ErrInvalidInput) {
		f.AddPostError = "Title: 1–200 bytes. Text: up to 64 KiB, required for regular posts."
		h.showPostForm(w, r, user, f)
		return
	}
	if !errors.Is(err, forum.ErrInvalidLink) && !errors.Is(err, forum.ErrInvalidImage) {
		failure(w, err)
		return
	}
	f.AddPostError = err.Error()
	h.showPostForm(w, r, user, f)
}

func (f postForm) attach(r *http.Request, draft *forum.PostDraft) error {
	if f.Type == "regular" {
		return nil
	}
	if f.Type == "link" {
		if f.Link == "" {
			return forum.ErrInvalidLink
		}
		draft.Link = f.Link
		return nil
	}
	if f.Type != "image" {
		return forum.ErrInvalidInput
	}
	if r.MultipartForm == nil || len(r.MultipartForm.File["image"]) != 1 {
		return forum.ErrInvalidImage
	}
	header := r.MultipartForm.File["image"][0]
	if header.Size > forum.MaxImageBytes {
		return forum.ErrInvalidImage
	}
	file, err := header.Open()
	if err != nil {
		return err
	}
	draft.Image, err = io.ReadAll(file)
	return errors.Join(err, file.Close())
}
