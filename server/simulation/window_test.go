package simulation_test

import (
	"fmt"
	"testing"
)

// Keep a reply form open until its parent falls out of the visible window.
func TestThreadWindow(t *testing.T) {
	t.Parallel()
	s := newSimulation(t, 9)
	b := &s.clients[0]
	path := b.publish("ada")
	b.comment(path)
	reply := b.replyForm(path)
	// Use independent IDs for bulk submissions instead of rendering all
	// the preceding comments again before every send.
	for i := range 500 {
		if i == 499 {
			b.request(path, nil)
		}
		b.request(path, commentForm(fmt.Sprintf("bulk%016x", i)))
	}
	b.request(path, nil)
	b.request(replyPath, reply)
	b.request(path, nil)
}
