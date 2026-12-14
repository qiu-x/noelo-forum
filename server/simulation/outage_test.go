package simulation_test

import "testing"

func TestStorageOutage(t *testing.T) {
	t.Parallel()
	s := newSimulation(t, 13)
	b := &s.clients[0]
	path := b.publish("ada")
	comment := b.commentForm(path)
	user := account("lin")
	pages := []string{activePath, feedPath, "/u/ada", path}
	for _, page := range pages {
		s.next.offline = true
		b.request(page, nil)
	}
	s.next.offline = true
	b.request(path, comment)
	s.next.offline = true
	s.clients[1].request("/register", user)

	s.clients[1].request("/register", user)
	s.clients[1].request("/login", user)
	b.request(path, comment)
	for _, page := range pages {
		s.clients[1].request(page, nil)
	}
}
