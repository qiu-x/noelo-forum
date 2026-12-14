package storage

import (
	"context"
	"log/slog"
	"slices"

	"forumapp/forum"
	"forumapp/internal/assert"

	"github.com/go-kivik/kivik/v4"
)

// Include row metadata and up to six JSON bytes per source byte (\u0000).
const (
	maxEvents           = 4096
	activityBytes int64 = 4 << 20
	summaryBytes  int64 = 4 << 20
	feedBytes     int64 = 10 << 20
	threadBytes   int64 = 26 << 20
)

func closeRows(rows *kivik.ResultSet) {
	if err := rows.Close(); err != nil {
		slog.Warn("close CouchDB result", slog.Any("error", err))
	}
}

func postRange(q forum.PostQuery) kivik.Option {
	params := map[string]any{
		"startkey": []any{q.Author, q.Tag, struct{}{}}, "endkey": []any{q.Author, q.Tag},
		"descending": true, "limit": q.Limit,
	}
	if w := q.Window; w != nil {
		params["startkey"] = []any{q.Author, q.Tag, w.Until.UnixMilli()}
		params["endkey"] = []any{q.Author, q.Tag, w.Since.UnixMilli()}
		if w.BeforeID != "" {
			params["startkey_docid"] = string(w.BeforeID)
			params["skip"] = 1
		}
	}
	return kivik.Params(params)
}

func (tx *repository) QuerySummaries(q forum.PostQuery) ([]forum.PostSummary, error) {
	options := postRange(q)
	var ids []string
	if q.Active {
		var err error
		ids, err = tx.activeIDs(q.Limit)
		if err != nil || len(ids) == 0 {
			return nil, err
		}
		options = kivik.Param("keys", ids)
	}
	ctx := context.WithValue(tx.ctx, responseBudget{}, summaryBytes)
	rows := tx.db.Query(ctx, design, "posts", options)
	defer closeRows(rows)
	posts := make([]forum.PostSummary, 0, q.Limit)
	for rows.Next() {
		id, err := rows.ID()
		if err != nil {
			return nil, err
		}
		if !assert.Check(ctx, len(posts) < q.Limit, "summary query respects limit") {
			return nil, assert.ErrInvariant
		}
		if q.Active && (!assert.Check(ctx, len(posts) < len(ids), "no extra active rows") ||
			!assert.Check(ctx, ids[len(posts)] == id, "active posts match activity order")) {
			return nil, assert.ErrInvariant
		}
		var value postDoc
		if err := rows.ScanValue(&value); err != nil {
			return nil, err
		}
		posts = append(posts, forum.PostSummary{
			ID: forum.PostID(id), Title: value.Title, Tags: value.Tags,
			Media:      forum.Media{Link: value.Link, ImageHash: value.ImageHash},
			Authorship: forum.Authorship{AuthorID: value.AuthorID, CreatedAt: value.CreatedAt},
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if q.Active && !assert.Check(tx.ctx, len(posts) == len(ids), "all active posts were loaded") {
		return nil, assert.ErrInvariant
	}
	return posts, nil
}

// Only the feed needs full documents.
func (tx *repository) QueryPosts(q forum.PostQuery) ([]forum.Post, error) {
	ctx := context.WithValue(tx.ctx, responseBudget{}, feedBytes)
	rows := tx.db.Query(ctx, design, "posts", postRange(q), kivik.IncludeDocs())
	defer closeRows(rows)
	posts := make([]forum.Post, 0, q.Limit)
	for rows.Next() {
		var doc postDoc
		if err := rows.ScanDoc(&doc); err != nil {
			return nil, err
		}
		if !assert.Check(ctx, doc.Type == forum.PostKind, "feed contains posts") ||
			!assert.Check(ctx, doc.Rev != "", "feed posts have revisions") ||
			!assert.Check(ctx, len(posts) < q.Limit, "feed respects query limit") {
			return nil, assert.ErrInvariant
		}
		posts = append(posts, doc.post())
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return posts, nil
}

// Read only IDs until we know which distinct posts to fetch. A popular post
// can have thousands of events and should only cost one document read.
func (tx *repository) activeIDs(limit int) ([]string, error) {
	ctx := context.WithValue(tx.ctx, responseBudget{}, activityBytes)
	rows := tx.db.Query(ctx, design, "active",
		kivik.Param("limit", maxEvents), kivik.Param("descending", true))
	defer closeRows(rows)
	ids := make([]string, 0, limit)
	seen := make(map[string]bool, limit)
	for event := 0; event < maxEvents && len(ids) < limit && rows.Next(); event++ {
		var id string
		if err := rows.ScanValue(&id); err != nil {
			return nil, err
		}
		if !assert.Check(tx.ctx, forum.ValidID("post", id), "activity points to a post") {
			return nil, assert.ErrInvariant
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}

// Read totals and the viewer's ballots from one view snapshot for the whole page.
func (tx *repository) Engagements(
	posts []forum.PostID, viewer forum.UserID,
) (map[forum.PostID]forum.Engagement, error) {
	keys := make([]string, 0, 2*len(posts))
	pending := make(map[string]forum.PostID, cap(keys))
	for _, post := range posts {
		keys = append(keys, string(post))
		pending[string(post)] = post
		if viewer != "" {
			key := voteID(viewer, forum.ResourceRef{Kind: forum.PostKind, ID: string(post)})
			keys = append(keys, key)
			pending[key] = post
		}
	}
	rows := tx.db.Query(tx.ctx, design, "totals",
		kivik.Param("keys", keys), kivik.Param("group", true))
	defer closeRows(rows)
	totals := make(map[forum.PostID]forum.Engagement, len(posts))
	for rows.Next() {
		var key string
		var counts []int64
		if err := rows.ScanKey(&key); err != nil {
			return nil, err
		}
		if err := rows.ScanValue(&counts); err != nil {
			return nil, err
		}
		id, ok := pending[key]
		if !assert.Check(tx.ctx, ok, "each aggregate key was requested once") ||
			!assert.Check(tx.ctx, len(counts) == 4, "totals have the expected shape") ||
			!assert.Check(tx.ctx, counts[3] == 0, "totals contain no invalid votes") {
			return nil, assert.ErrInvariant
		}
		delete(pending, key)
		e := totals[id]
		if key == string(id) {
			e.Upvotes, e.Downvotes, e.CommentCount = counts[0], counts[1], counts[2]
		} else {
			if !assert.Check(tx.ctx, counts[2] == 0, "ballot contains no comments") ||
				!assert.Check(tx.ctx, counts[0] == 0 || counts[0] == 1, "single upvote") ||
				!assert.Check(tx.ctx, counts[1] == 0 || counts[1] == 1, "single downvote") ||
				!assert.Check(tx.ctx, counts[0]+counts[1] <= 1, "one direction per ballot") {
				return nil, assert.ErrInvariant
			}
			if counts[0] == 1 {
				e.ViewerVote = forum.VoteUp
			}
			if counts[1] == 1 {
				e.ViewerVote = forum.VoteDown
			}
		}
		totals[id] = e
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range posts {
		if !assert.Check(tx.ctx, pending[string(id)] == "", "post has an aggregate row") {
			return nil, assert.ErrInvariant
		}
	}
	return totals, nil
}

func (tx *repository) ListComments(post forum.PostID) ([]forum.Comment, error) {
	if !forum.ValidID("post", string(post)) {
		return nil, forum.ErrInvalidInput
	}
	ctx := context.WithValue(tx.ctx, responseBudget{}, threadBytes)
	rows := tx.db.Query(ctx, design, "comments", kivik.IncludeDocs(), kivik.Params(map[string]any{
		"startkey": []any{post, struct{}{}}, "endkey": []any{post},
		"descending": true, "limit": forum.CommentWindow + 1,
	}))
	defer closeRows(rows)
	var comments []forum.Comment
	for rows.Next() {
		var doc commentDoc
		if err := rows.ScanDoc(&doc); err != nil {
			return nil, err
		}
		if !assert.Check(ctx, doc.Type == forum.CommentKind, "thread contains comments") ||
			!assert.Check(ctx, doc.Rev != "", "comments have revisions") ||
			!assert.Check(ctx, len(comments) <= forum.CommentWindow, "thread respects window") {
			return nil, assert.ErrInvariant
		}
		comments = append(comments, doc.comment())
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.Reverse(comments)
	return comments, nil
}
