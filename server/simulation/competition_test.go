package simulation_test

import "testing"

func TestCompetingCommands(t *testing.T) {
	t.Parallel()
	s := newSimulation(t, 15)
	a, b := &s.clients[0], &s.clients[1]
	user := account("ada")
	a.request("/register", user)
	a.request("/login", user)
	b.request("/login", user)

	// Two sessions submit the same post, then competing text under a
	// single comment ID. The nested request runs to completion first.
	post := a.postForm("ada")
	s.next.compete = func() { b.request(addPostPath, post) }
	a.request(addPostPath, post)
	post.Set("title", "changed after submission")
	b.request(addPostPath, post)
	path := a.latestPost("ada")
	comment := a.commentForm(path)
	s.next.compete = func() {
		other := commentForm(comment.Get(commandField))
		other.Set(commentField, "second submission")
		b.request(path, other)
	}
	a.request(path, comment)
	// Reusing the parent command as a reply must never construct a cycle.
	reply := a.replyForm(path)
	reply.Set(commandField, comment.Get(commandField))
	a.request(replyPath, reply)

	// Race both a create and an update of this user's ballot. The first
	// request has already loaded the version when the second writes.
	s.next.compete = func() { b.vote(path, "-") }
	a.vote(path, "+")
	s.next.compete = func() { b.vote(path, "-") }
	a.vote(path, "-")
	b.request(path, nil)
	a.request(activePath, nil)
	a.request(feedPath, nil)
}
