package simulation_test

import "testing"

func TestActiveThreads(t *testing.T) {
	t.Parallel()
	s := newSimulation(t, 21)
	a, b := &s.clients[0], &s.clients[1]
	first, second := a.publish("ada"), b.publish("lin")
	b.comment(first)
	a.request(activePath, nil)
	a.vote(second, "+")
	b.request(activePath, nil)
	a.request(replyPath, a.replyForm(first))
	b.request(activePath, nil)
	a.vote(second, "+")
	a.request(activePath, nil)
	a.vote(second, "0")
	b.request(activePath, nil)
	b.request("/top", nil)
}
