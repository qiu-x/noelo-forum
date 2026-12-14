package simulation_test

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestPostMedia(t *testing.T) {
	t.Parallel()
	s := newSimulation(t, 23)
	b := &s.clients[0]
	b.request("/login", account("editor"))
	link := b.postForm("Club calendar")
	link.Set("post_type", "link")
	link.Set("news", "on")
	link.Del("text")
	for _, address := range []string{"", "relative/path", "https://example.org/?a=1&b=2"} {
		link.Set("link", address)
		b.request(addPostPath, link)
	}
	link.Set("link", "https://example.org/changed")
	b.request(addPostPath, link)
	path := b.latestPost("editor")
	b.request(path, nil)
	b.request(path+"/image", nil)

	photo := b.postForm("Workshop photos")
	photo.Set("post_type", "image")
	photo.Set("news", "on")
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 317, 113))); err != nil {
		t.Fatal(err)
	}
	b.upload(t, photo, data.Bytes()[:40])
	s.next.loseAck = true
	b.upload(t, photo, data.Bytes())
	b.upload(t, photo, data.Bytes())
	path = b.latestPost("editor")
	b.comment(path)
	b.vote(path, "+")
	s.restart()
	for _, page := range []string{path, path + "/thumbnail", path + "/image", activePath,
		newsPath, feedPath, "/top"} {
		b.request(page, nil)
	}
}
