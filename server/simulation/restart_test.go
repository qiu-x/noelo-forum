package simulation_test

import "testing"

func TestRestart(t *testing.T) {
	t.Parallel()
	s := newSimulation(t, 12)
	b := &s.clients[0]
	path := b.publish("ada")
	b.vote(path, "+")
	b.comment(path)
	reply := b.replyForm(path)
	s.next.loseAck = true
	b.request(replyPath, reply)

	// The browser keeps its cookie and pending form, but the new router
	// has no sessions. Sign back in and replay the outstanding command.
	s.restart()
	b.request(replyPath, reply)
	b.request("/login", account("ada"))
	b.request(replyPath, reply)
	b.request(path, nil)
	b.vote(path, "-")
	b.comment(path)
	b.request(path, nil)
	b.request(activePath, nil)
	b.request(feedPath, nil)
}
