// Package page translates HTTP requests into forum commands and renders their results.
package page

import (
	"embed"
	"net/http"
	"strings"

	"forumapp/forum"
	"forumapp/session"
)

//go:embed content/*
var assets embed.FS

type handlers struct {
	app          forum.Forum
	sessions     *session.Sessions
	loginPage    view[loginForm]
	registerPage view[registerForm]
	postPage     view[postForm]
	topPage      view[topPage]
	profilePage  view[profile]
	threadPage   view[threadPage]
}

func New(app forum.Forum, sessions *session.Sessions) http.Handler {
	h := handlers{app: app, sessions: sessions,
		loginPage:    bind[loginForm](sessions, "login"),
		registerPage: bind[registerForm](sessions, "register"),
		postPage:     bind[postForm](sessions, "addpost"),
		topPage:      bind[topPage](sessions, "top", "article", "vote"),
		profilePage:  bind[profile](sessions, "user_page", "article", "vote"),
		threadPage: bind[threadPage](sessions,
			"textpost", "article", "vote", "comments", "comment"),
	}
	mux := http.NewServeMux()
	mux.Handle("GET /content/{file}", http.FileServerFS(assets))
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, assets, "content/favicon.ico")
	})
	mux.Handle("GET /{$}", http.RedirectHandler("/active", http.StatusSeeOther))
	mux.HandleFunc("GET /about", bind[struct{}](sessions, "about").blank)
	large := make(chan struct{}, 2)
	mux.Handle("GET /feed", admit(large, http.HandlerFunc(h.feed)))
	mux.Handle("GET /top", admit(large, http.HandlerFunc(h.top)))
	news := bind[postListPage](sessions, "news", "article", "vote")
	mux.HandleFunc("GET /news", h.postList(news, forum.NewsQuery()))
	list := bind[postListPage](sessions, "active_section", "article", "vote")
	mux.HandleFunc("GET /active", h.postList(list, forum.PostQuery{Active: true, Limit: 10}))
	for _, tag := range forum.PublicTags() {
		mux.HandleFunc("GET /tag/"+tag, h.postList(list, forum.PostQuery{Tag: tag, Limit: 20}))
	}
	mux.HandleFunc("GET /u/{id}", h.permalinks(large))
	mux.HandleFunc("GET /u/{id}/image", h.image(false))
	mux.HandleFunc("GET /u/{id}/thumbnail", h.image(true))
	mux.HandleFunc("POST /u/{id}", h.postActions())
	mux.HandleFunc("POST /reply", h.signedIn(h.reply))
	mux.HandleFunc("GET /addpost", h.signedIn(h.newPost))
	mux.Handle("POST /addpost", admit(make(chan struct{}, 2), h.signedIn(h.publish)))
	mux.HandleFunc("GET /logout", h.logout)
	mux.HandleFunc("GET /login", h.loginPage.blank)
	mux.HandleFunc("GET /register", h.registerPage.blank)
	// Share a smaller budget for password work so readers retain capacity.
	accounts := make(chan struct{}, 4)
	mux.Handle("POST /login", admit(accounts, http.HandlerFunc(h.login)))
	mux.Handle("POST /register", admit(accounts, http.HandlerFunc(h.register)))
	return admit(make(chan struct{}, 16), requestLimits(mux))
}

func (h handlers) permalinks(large chan struct{}) http.HandlerFunc {
	byKind := map[string]http.HandlerFunc{
		forum.PostKind:    admit(large, http.HandlerFunc(h.thread)).ServeHTTP,
		forum.CommentKind: h.commentLink,
	}
	return func(w http.ResponseWriter, r *http.Request) {
		kind, _, typed := strings.Cut(r.PathValue("id"), ":")
		if !typed {
			h.profile(w, r)
			return
		}
		next := byKind[kind]
		if next == nil {
			http.NotFound(w, r)
			return
		}
		next(w, r)
	}
}
