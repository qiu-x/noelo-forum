package simulation_test

import (
	"cmp"
	"slices"

	"forumapp/forum"
)

func (d *disk) QueryPosts(q forum.PostQuery) ([]forum.Post, error) {
	if err := d.read(); err != nil {
		return nil, err
	}
	var posts []forum.Post
	seen := make(map[forum.PostID]bool)
	for _, e := range d.events(q.Active) {
		if len(posts) >= q.Limit {
			break
		}
		if w := q.Window; w != nil {
			if e.at < w.Since.UnixMilli() || e.at > w.Until.UnixMilli() {
				continue
			}
			if w.BeforeID != "" && e.at == w.Until.UnixMilli() && e.post >= w.BeforeID {
				continue
			}
		}
		p := d.posts[e.post]
		if seen[p.ID] || q.Author != "" && p.AuthorID != q.Author {
			continue
		}
		if q.Tag != "" && !slices.Contains(p.Tags, q.Tag) {
			continue
		}
		seen[p.ID] = true
		posts = append(posts, p)
	}
	return posts, nil
}

func (d *disk) QuerySummaries(q forum.PostQuery) ([]forum.PostSummary, error) {
	posts, err := d.QueryPosts(q)
	if err != nil {
		return nil, err
	}
	out := make([]forum.PostSummary, len(posts))
	for i, p := range posts {
		out[i] = forum.PostSummary{ID: p.ID, Authorship: p.Authorship, Title: p.Title,
			Tags: p.Tags, Media: p.Media}
	}
	return out, nil
}

// The views key by millisecond. Equal keys are ordered by the source
// document ID, not by insertion order or the ID of the referenced post.
type event struct {
	at   int64
	doc  string
	post forum.PostID
}

func (d *disk) events(active bool) []event {
	var events []event
	for _, p := range d.posts {
		at := p.CreatedAt
		if active {
			at = p.UpdatedAt
		}
		events = append(events, event{at.UnixMilli(), string(p.ID), p.ID})
	}
	if active {
		for _, c := range d.comments {
			events = append(events, event{c.CreatedAt.UnixMilli(), string(c.ID), c.PostID})
		}
		for key, r := range d.votes {
			post := key.target.ParentPost
			if key.target.Kind == forum.PostKind {
				post = forum.PostID(key.target.ID)
			}
			doc := "vote:" + string(key.user) + ":" + key.target.ID
			events = append(events, event{r.vote.UpdatedAt.UnixMilli(), doc, post})
		}
	}
	slices.SortFunc(events, func(a, b event) int {
		return cmp.Or(cmp.Compare(b.at, a.at), cmp.Compare(b.doc, a.doc))
	})
	const maxEvents = 4096
	if active && len(events) > maxEvents {
		return events[:maxEvents]
	}
	return events
}
