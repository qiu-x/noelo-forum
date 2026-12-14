package simulation_test

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// Only cookies, links and form fields from HTTP responses guide navigation.
type browser struct {
	ctx     context.Context
	handler http.Handler
	cookies []*http.Cookie
}

func (b *browser) request(path string, form url.Values) string {
	return b.requestAs(path, form, "text/html")
}

func (b *browser) requestAs(path string, form url.Values, accept string) string {
	method := http.MethodGet
	if form != nil {
		method = http.MethodPost
	}
	r := httptest.NewRequestWithContext(b.ctx, method, path, strings.NewReader(form.Encode()))
	r.Header.Set("Accept", accept)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return b.send(r)
}

func (b *browser) upload(t *testing.T, form url.Values, data []byte) {
	t.Helper()
	var body bytes.Buffer
	parts := multipart.NewWriter(&body)
	for key, values := range form {
		for _, value := range values {
			if err := parts.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	file, err := parts.CreateFormFile("image", "picture.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := parts.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(b.ctx, http.MethodPost, addPostPath, &body)
	r.Header.Set("Content-Type", parts.FormDataContentType())
	b.send(r)
}

func (b *browser) send(r *http.Request) string {
	for _, c := range b.cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	b.handler.ServeHTTP(w, r)
	response := http.Response{Header: w.Header()}
	if cookies := response.Cookies(); len(cookies) > 0 {
		b.cookies = cookies
	}
	return w.Body.String()
}

const (
	activePath   = "/active"
	newsPath     = "/news"
	feedPath     = "/feed"
	addPostPath  = "/addpost"
	replyPath    = "/reply"
	commandField = "command_id"
	commentField = "comment"
)

func account(name string) url.Values {
	return url.Values{"uname": {name}, "email": {name + "@example.org"}, "psw": {"simulation"}}
}

func (b *browser) publish(name string) string {
	form := account(name)
	b.request("/register", form)
	b.request("/login", form)
	b.request(addPostPath, b.postForm(name))
	return b.latestPost(name)
}

func (b *browser) latestPost(name string) string {
	profile := b.request("/u/"+name, nil)
	_, link, _ := strings.Cut(profile, `href="/u/post:`)
	id, _, _ := strings.Cut(link, `"`)
	return "/u/post:" + id
}

// A thread has a separate command ID for each form, including every reply.
func (b *browser) form(path, marker string) string {
	for part := range strings.SplitSeq(b.request(path, nil), "</form>") {
		if strings.Contains(part, marker) {
			return part
		}
	}
	return ""
}

func hidden(form, name string) string {
	_, field, _ := strings.Cut(form, `name="`+name+`" value="`)
	value, _, _ := strings.Cut(field, `"`)
	return value
}

func (b *browser) postForm(name string) url.Values {
	form := b.form(addPostPath, `action="/addpost"`)
	return url.Values{
		"post_type": {"regular"},
		"title":     {name}, "text": {"first post"}, commandField: {hidden(form, commandField)},
	}
}

func commentForm(command string) url.Values {
	return url.Values{"type": {commentField}, commentField: {"top level"}, commandField: {command}}
}

func (b *browser) commentForm(path string) url.Values {
	form := b.form(path, `name="type" value="comment"`)
	return commentForm(hidden(form, commandField))
}

func (b *browser) comment(path string) {
	b.request(path, b.commentForm(path))
}

func (b *browser) replyForm(path string) url.Values {
	form := b.form(path, `action="/reply"`)
	return url.Values{
		"location": {hidden(form, "location")}, "user_location": {hidden(form, "user_location")},
		commentField: {"reply"}, commandField: {hidden(form, commandField)},
	}
}

func (b *browser) vote(path, sign string) {
	b.requestAs(path, voteForm(sign), "text/plain")
}

func voteForm(sign string) url.Values {
	return url.Values{"type": {"vote"}, "vote_type": {sign}}
}
