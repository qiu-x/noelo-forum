package page

import (
	"encoding/xml"
	"html"
	"net/http"
	"time"

	"forumapp/forum"
	"forumapp/internal/assert"
)

type feed struct {
	XMLName     xml.Name `xml:"rss"`
	Version     string   `xml:"version,attr"`
	DublinCore  string   `xml:"xmlns:dc,attr"`
	Title       string   `xml:"channel>title"`
	Link        string   `xml:"channel>link"`
	Description string   `xml:"channel>description"`
	Items       []item   `xml:"channel>item"`
}

type item struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        string `xml:"guid"`
	Author      string `xml:"dc:creator"`
	Published   string `xml:"pubDate"`
	Description string `xml:"description"`
}

func (h handlers) feed(w http.ResponseWriter, r *http.Request) {
	posts, err := h.app.With(r.Context()).Feed()
	if err != nil {
		failure(w, err)
		return
	}
	scheme := "http://"
	if r.TLS != nil {
		scheme = "https://"
	}
	base := scheme + r.Host
	f := feed{
		Version: "2.0", DublinCore: "http://purl.org/dc/elements/1.1/",
		Title: "comp.sci - Club", Link: base + "/news",
		Description: "Announcements from comp.sci - Club",
		Items:       make([]item, len(posts)),
	}
	for i, p := range posts {
		link := base + postLink(p.ID)
		description := html.EscapeString(p.Body)
		if p.Link != "" {
			address := html.EscapeString(p.Link)
			description = `<p><a href="` + address + `">` + address + `</a></p>` + description
		}
		if p.ImageHash != "" {
			description = `<p><img src="` + html.EscapeString(link) + `/image" alt="` +
				html.EscapeString(p.Title) + `"></p>` + description
		}
		f.Items[i] = item{
			Title: p.Title, Link: link, GUID: link,
			Author:      forum.UserNameFromID(p.AuthorID),
			Published:   p.CreatedAt.UTC().Format(time.RFC1123Z),
			Description: description,
		}
	}
	// Budget for HTML then XML escaping of 20 × 64 KiB plus links and titles.
	buf := renderBuffer{limitBytes: 14 << 20}
	buf.data.WriteString(xml.Header)
	if err := xml.NewEncoder(&buf).Encode(f); err != nil {
		assert.Check(r.Context(), false, "encode bounded RSS feed: "+err.Error())
		failure(w, assert.ErrInvariant)
		return
	}
	buf.send(w, "application/rss+xml; charset=utf-8")
}
