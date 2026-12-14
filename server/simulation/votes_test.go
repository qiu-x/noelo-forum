package simulation_test

import "testing"

func TestUndoVote(t *testing.T) {
	t.Parallel()
	s := newSimulation(t, 18)
	a, b := &s.clients[0], &s.clients[1]
	first, second := a.publish("ada"), b.publish("lin")
	a.vote(first, "+")
	b.vote(first, "-")
	a.vote(second, "-")
	a.request(activePath, nil)
	b.request(activePath, nil)

	// Retry the same clear command after losing its acknowledgement.
	s.next.loseAck = true
	a.vote(first, "0")
	a.vote(first, "0")
	b.vote(first, "+")
	b.request(first, voteForm("0"))
	a.vote(second, "0")
	for _, path := range []string{first, second, activePath, "/u/ada"} {
		a.request(path, nil)
		b.request(path, nil)
	}
}
