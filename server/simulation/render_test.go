package simulation_test

import (
	"fmt"
	"strings"
	"testing"
)

// Fill both large responses with text that expands when escaped. The normal
// renderers enforce their byte budgets before sending the first response byte.
func TestRenderBudgets(t *testing.T) {
	t.Parallel()
	s := newSimulation(t, 16)
	b := &s.clients[0]
	b.request("/login", account("editor"))
	text := strings.Repeat("&", 64<<10)
	for i := range 20 {
		form := b.postForm(fmt.Sprintf("long post %d", i))
		form.Set("text", text)
		form.Set("news", "on")
		b.request(addPostPath, form)
	}
	b.request(newsPath, nil)
	b.request(feedPath, nil)
	path := b.latestPost("editor")
	for i := range 500 {
		form := commentForm(fmt.Sprintf("render%016x", i))
		form.Set(commentField, text[:8<<10])
		b.request(path, form)
	}
	b.request(path, nil)
	b.request(activePath, nil)
}
