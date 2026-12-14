package simulation_test

import (
	"testing"
	"time"
)

func TestSessionExpiry(t *testing.T) {
	t.Parallel()
	s := newSimulation(t, 17)
	a, b := &s.clients[0], &s.clients[1]
	path := a.publish("ada")
	b.publish("lin")
	// Remove a newer entry, then let login reclaim the oldest expired one.
	b.request("/logout", nil)
	b.request("/login", account("lin"))
	s.advance(7 * 24 * time.Hour)
	a.request("/login", account("ada"))
	b.vote(path, "+")
	b.request("/login", account("lin"))
	a.request("/logout", nil)
	b.comment(path)
	b.request(path, nil)
}
