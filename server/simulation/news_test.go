package simulation_test

import "testing"

func TestAnnouncements(t *testing.T) {
	t.Parallel()
	s := newSimulation(t, 19)
	editor, member := &s.clients[0], &s.clients[1]
	member.publish("ada")
	form := member.postForm("Member post")
	form.Set("news", "on")
	member.request(addPostPath, form)
	member.request(newsPath, nil)
	member.request(feedPath, nil)

	editor.request("/login", account("editor"))
	announcement := editor.postForm("Scheduled maintenance")
	announcement.Set("news", "on")
	s.next.loseAck = true
	editor.request(addPostPath, announcement)
	editor.request(addPostPath, announcement)
	editor.request(addPostPath, editor.postForm("Ordinary discussion"))
	s.restart()
	for _, path := range []string{activePath, newsPath, feedPath, "/u/editor"} {
		member.request(path, nil)
	}
}
