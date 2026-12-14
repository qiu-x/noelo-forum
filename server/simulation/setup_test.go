package simulation_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"testing"
	"time"

	"forumapp/forum"
	"forumapp/internal/assert"
	"forumapp/page"
	"forumapp/session"

	"golang.org/x/crypto/bcrypt"
)

type simulation struct {
	clients [2]browser
	next    faults
	restart func()
	advance func(time.Duration)
}

// Keep the repository behind the HTTP boundary. Each seed runs synchronously
// so an application assertion can stop its calling test on the exact request.
func newSimulation(t *testing.T, seed uint64) *simulation {
	t.Helper()
	s := &simulation{}
	db := &disk{
		users: make(map[forum.UserID]forum.User), posts: make(map[forum.PostID]forum.Post),
		images:   make(map[forum.PostID]forum.PostImages),
		comments: make(map[forum.CommentID]forum.Comment), votes: make(map[ballot]record),
		revisions: make(map[forum.PostID]int), now: time.Unix(1700000000, 0),
	}
	// Only the operator can provision an admin, outside the HTTP router.
	hash, err := bcrypt.GenerateFromPassword([]byte(account("editor").Get("psw")), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	editor := forum.NewUserID("editor")
	db.users[editor] = forum.User{ID: editor, Email: "editor@example.org", Admin: true,
		CreatedAt: db.now, PasswordHash: string(hash)}
	ids := rand.New(rand.NewPCG(seed, 13))
	tick := time.Millisecond
	if seed == 7 || seed == 20 {
		tick = 0
	}
	clock := func() time.Time {
		db.now = db.now.Add(tick)
		return db.now
	}
	var router http.Handler
	s.advance = func(elapsed time.Duration) { db.now = db.now.Add(elapsed) }
	s.restart = func() {
		app := forum.New(func(context.Context) forum.Repository { return db }, clock,
			func() string { return fmt.Sprintf("%016x", ids.Uint64()) })
		sessions := session.NewSessions(func() time.Time { return db.now })
		router = page.New(app, sessions)
	}
	s.restart()
	step := 0
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		step++
		requestStep := step
		// A nested HTTP command gets its own faults and step. Restore the
		// suspended request's schedule, not the disk or clock, on return.
		previous := db.faults
		db.faults, s.next = s.next, faults{}
		defer func() { db.faults = previous }()
		ctx := assert.Simulation(r.Context(), func(invariant string) {
			t.Fatalf("seed=%d step=%d %s %s: %s",
				seed, requestStep, r.Method, r.URL.Path, invariant)
		})
		router.ServeHTTP(w, r.WithContext(ctx))
	})
	for i := range s.clients {
		s.clients[i] = browser{ctx: t.Context(), handler: handler}
	}
	return s
}
