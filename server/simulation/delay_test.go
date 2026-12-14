package simulation_test

import (
	"testing"
	"time"
)

func TestDelayedReads(t *testing.T) {
	t.Parallel()
	s := newSimulation(t, 14)
	b := &s.clients[0]
	path := b.publish("ada")
	b.comment(path)
	reply := b.replyForm(path)
	vote := voteForm("+")
	for _, delay := range []time.Duration{6 * time.Second, time.Second} {
		s.next.readDelay = delay
		b.request(replyPath, reply)
		s.next.readDelay = delay
		b.request(path, vote)
		for _, page := range []string{path, activePath, feedPath} {
			s.next.readDelay = delay
			b.request(page, nil)
		}
	}
	b.request(path, nil)
}
