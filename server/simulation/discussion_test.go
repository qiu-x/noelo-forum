package simulation_test

import (
	"math/rand/v2"
	"strconv"
	"testing"
)

func TestSimulation(t *testing.T) {
	t.Parallel()
	for seed := uint64(1); seed <= 8; seed++ {
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) {
			t.Parallel()
			s := newSimulation(t, seed)
			clients := &s.clients
			clients[0].request("/about", nil)
			paths := [2]string{clients[0].publish("ada"), clients[1].publish("lin")}
			rng := rand.New(rand.NewPCG(seed, 7))
			discuss := s.actions(rng, paths, seed)
			for range 128 {
				discuss(&clients[rng.IntN(len(clients))])
			}
			for _, path := range []string{activePath, newsPath, feedPath, paths[0], paths[1]} {
				clients[0].request(path, nil)
			}
		})
	}
}

func (s *simulation) actions(rng *rand.Rand, paths [2]string, seed uint64) func(*browser) {
	votes := rand.New(rand.NewPCG(seed, 17))
	thread := func() string { return paths[rng.IntN(len(paths))] }
	reply := func(b *browser, path string) {
		// Selecting independently also generates cross-thread replies.
		form := b.replyForm(thread())
		if form.Get("user_location") == "" {
			// No reply form yet. Start a discussion instead.
			b.comment(path)
			return
		}
		form.Set("location", path)
		b.request(replyPath, form)
	}
	replayVote := func(b *browser, path string) {
		sign := [2]string{"+", "-"}[rng.IntN(2)]
		for range 2 {
			s.next = faults{conflicts: votes.IntN(4), loseAck: votes.IntN(8) == 0}
			b.vote(path, sign)
		}
	}
	choices := [...]func(*browser, string){
		(*browser).comment, reply, replayVote, replayVote, replayVote,
	}
	return func(b *browser) {
		path := thread()
		choices[rng.IntN(len(choices))](b, path)
		b.request(path, nil)
	}
}
