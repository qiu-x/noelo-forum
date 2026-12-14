package simulation_test

import (
	"net/url"
	"testing"
)

// Send the exact same form again on both sides of the commit boundary.
func TestInterruptedWrites(t *testing.T) {
	t.Parallel()
	for _, run := range []struct {
		name  string
		seed  uint64
		fault faults
	}{
		{"before-commit", 10, faults{interrupt: true}},
		{"lost-ack", 11, faults{loseAck: true}},
	} {
		t.Run(run.name, func(t *testing.T) {
			t.Parallel()
			s := newSimulation(t, run.seed)
			b := &s.clients[0]
			retry := func(path string, form url.Values) {
				s.next = run.fault
				b.request(path, form)
				b.request(path, form)
			}

			user := account("ada")
			retry("/register", user)
			b.request("/login", user)
			retry(addPostPath, b.postForm("ada"))
			path := b.latestPost("ada")
			retry(path, b.commentForm(path))
			retry(replyPath, b.replyForm(path))
			retry(path, voteForm("+"))
			retry(path, voteForm("-"))
			b.request(path, nil)
			b.request(activePath, nil)
			b.request(feedPath, nil)
		})
	}
}
