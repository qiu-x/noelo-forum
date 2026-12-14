package simulation_test

import (
	"testing"
	"time"
)

func TestRollingTop(t *testing.T) {
	t.Parallel()
	s := newSimulation(t, 20)
	b := &s.clients[0]
	first := b.publish("ada")
	b.vote(first, "+")
	// Force a page boundary inside a group of identical publication times.
	s.advance(time.Millisecond)
	for range 101 {
		b.request(addPostPath, b.postForm("Newer discussion"))
	}
	b.request("/top", nil)
	elapsed := time.Millisecond
	for _, period := range []struct {
		path string
		days int
	}{{"/top?range=week", 7}, {"/top?range=month", 30}, {"/top?range=year", 365}} {
		cutoff := time.Duration(period.days) * 24 * time.Hour
		s.advance(cutoff - elapsed)
		b.request(period.path, nil)
		s.advance(time.Nanosecond)
		b.request(period.path, nil)
		elapsed = cutoff + time.Nanosecond
	}
	s.advance(time.Millisecond)
	b.request("/top?range=year", nil)
}
