package session

import (
	"container/list"
	"crypto/rand"
	"net/http"
	"sync"
	"time"

	"forumapp/forum"
	"forumapp/internal/assert"
)

const (
	cookie   = "session_token"
	lifetime = 7 * 24 * time.Hour
	capacity = 16384
)

type Sessions struct {
	mu      sync.Mutex
	clock   func() time.Time
	byToken map[string]session
	expiry  list.List
}

type session struct {
	user    forum.UserID
	expires time.Time
	entry   *list.Element
}

func NewSessions(clock func() time.Time) *Sessions {
	return &Sessions{clock: clock, byToken: make(map[string]session)}
}

func (s *Sessions) User(r *http.Request) forum.UserID {
	c, err := r.Cookie(cookie)
	if err != nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.byToken[c.Value]
	if !s.clock().Before(v.expires) {
		s.remove(c.Value)
		return ""
	}
	return v.user
}

func (s *Sessions) Login(w http.ResponseWriter, r *http.Request, user forum.UserID) bool {
	token := rand.Text()
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock()
	// A fixed lifetime keeps expiry in insertion order. One removal makes
	// enough space even if all sessions expired at once.
	if first := s.expiry.Front(); first != nil {
		oldest, ok := first.Value.(string)
		if !assert.Check(r.Context(), ok, "expiry queue holds tokens") ||
			!assert.Check(r.Context(), s.byToken[oldest].entry == first, "oldest token indexed") {
			return false
		}
		if !now.Before(s.byToken[oldest].expires) {
			s.remove(oldest)
		}
	}
	if len(s.byToken) >= capacity {
		return false
	}
	_, exists := s.byToken[token]
	if !assert.Check(r.Context(), !exists, "new session token is unique") ||
		!assert.Check(r.Context(), len(s.byToken) == s.expiry.Len(), "sessions match queue") {
		return false
	}
	s.byToken[token] = session{
		user: user, expires: now.Add(lifetime), entry: s.expiry.PushBack(token),
	}
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: int(lifetime.Seconds())})
	return true
}

func (s *Sessions) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookie); err == nil {
		s.mu.Lock()
		s.remove(c.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: cookie, Path: "/", MaxAge: -1, HttpOnly: true})
}

func (s *Sessions) remove(token string) {
	if v, ok := s.byToken[token]; ok {
		s.expiry.Remove(v.entry)
		delete(s.byToken, token)
	}
}
