package simulation_test

import "testing"

func TestPostTags(t *testing.T) {
	t.Parallel()
	const club = "club"
	s := newSimulation(t, 22)
	member, editor := &s.clients[0], &s.clients[1]
	member.publish("ada")
	post := member.postForm("Repair night")
	post["tag"] = []string{"event", "hardware", club}
	s.next.loseAck = true
	member.request(addPostPath, post)
	post["tag"] = []string{club, "hardware", "event"}
	member.request(addPostPath, post)
	member.request(member.latestPost("ada"), nil)

	for _, tags := range [][]string{{"news"}, {club, club}, {"unknown"}} {
		invalid := member.postForm("Invalid selection")
		invalid["tag"] = tags
		member.request(addPostPath, invalid)
	}
	editor.request("/login", account("editor"))
	announcement := editor.postForm("New opening hours")
	announcement.Set("tag", club)
	announcement.Set("news", "on")
	editor.request(addPostPath, announcement)
	s.restart()
	for _, path := range []string{
		"/tag/club", "/tag/hardware", "/tag/event", "/tag/news", "/tag/meta",
		activePath, newsPath, feedPath, "/top", member.latestPost("editor"),
	} {
		member.request(path, nil)
	}
}
