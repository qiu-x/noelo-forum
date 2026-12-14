package page

import (
	"errors"
	"net/http"

	"forumapp/forum"
)

type loginForm struct{ LoginStatus string }
type registerForm struct{ RegisterStatus string }

func (h handlers) login(w http.ResponseWriter, r *http.Request) {
	id := forum.NewUserID(r.PostFormValue("uname"))
	user, err := h.app.With(r.Context()).Authenticate(id, r.PostFormValue("psw"))
	if errors.Is(err, forum.ErrNotFound) || errors.Is(err, forum.ErrInvalidInput) {
		h.loginPage(w, r, loginForm{LoginStatus: "Invalid username or password"})
		return
	}
	if err != nil {
		failure(w, err)
		return
	}
	if !h.sessions.Login(w, r, user) {
		http.Error(w, "Too many active sessions", http.StatusServiceUnavailable)
		return
	}
	http.Redirect(w, r, "/active", http.StatusSeeOther)
}

func (h handlers) logout(w http.ResponseWriter, r *http.Request) {
	h.sessions.Logout(w, r)
	http.Redirect(w, r, "/active", http.StatusSeeOther)
}

func (h handlers) register(w http.ResponseWriter, r *http.Request) {
	err := h.app.With(r.Context()).Register(forum.Registration{
		Username: r.PostFormValue("uname"), Email: r.PostFormValue("email"),
		Password: r.PostFormValue("psw"),
	})
	if errors.Is(err, forum.ErrInvalidInput) {
		h.registerPage(w, r, registerForm{RegisterStatus: "Invalid registration request"})
		return
	}
	if errors.Is(err, forum.ErrUserExists) {
		h.registerPage(w, r, registerForm{RegisterStatus: "Account already exists"})
		return
	}
	if err != nil {
		failure(w, err)
		return
	}
	h.registerPage(w, r, registerForm{RegisterStatus: "success"})
}
