package forum

import (
	"errors"
	"slices"
	"time"
	"unicode/utf8"

	"forumapp/internal/assert"
)

const (
	maxPosts      = 100
	maxTitleBytes = 200
	maxPostBytes  = 64 << 10
	maxSlugBytes  = 255
)

type PostQuery struct {
	Author UserID
	Tag    string
	Limit  int
	Active bool
	Window *PostWindow
}

type PostWindow struct {
	Since, Until time.Time
	BeforeID     PostID
}

type PostSummary struct {
	Authorship
	Engagement
	Media
	ID    PostID
	Title string
	Tags  []string
}

func NewsQuery() PostQuery {
	return PostQuery{Tag: NewsTag, Limit: 20}
}

func (s Systems) Profile(author, viewer UserID) ([]PostSummary, error) {
	if _, err := s.account(author); err != nil {
		return nil, err
	}
	return s.ListSummaries(PostQuery{Author: author, Limit: maxPosts}, viewer)
}

func (s Systems) ListSummaries(q PostQuery, viewer UserID) ([]PostSummary, error) {
	if q.Limit < 1 || q.Limit > maxPosts {
		return nil, ErrInvalidInput
	}
	if q.Active && (q.Author != "" || q.Tag != "" || q.Window != nil) {
		return nil, ErrInvalidInput
	}
	if q.Tag != "" && q.Tag != NewsTag && !slices.Contains(PublicTags(), q.Tag) {
		return nil, ErrInvalidInput
	}
	posts, err := s.repo.QuerySummaries(q)
	if err != nil {
		return nil, err
	}
	if !assert.Check(s.ctx, len(posts) <= q.Limit, "post query respects limit") {
		return nil, assert.ErrInvariant
	}
	seen := make(map[PostID]bool, len(posts))
	ids := make([]PostID, len(posts))
	for i, p := range posts {
		if !s.checkSummary(p) || !assert.Check(s.ctx, !seen[p.ID], "post list has no duplicates") {
			return nil, assert.ErrInvariant
		}
		if !q.Active && i > 0 && !assert.Check(s.ctx,
			posts[i-1].CreatedAt.UnixMilli() >= p.CreatedAt.UnixMilli(), "newest post first") {
			return nil, assert.ErrInvariant
		}
		if q.Author != "" && !assert.Check(s.ctx, q.Author == p.AuthorID, "post matches author") {
			return nil, assert.ErrInvariant
		}
		if q.Tag != "" && !assert.Check(s.ctx, slices.Contains(p.Tags, q.Tag), "post matches tag") {
			return nil, assert.ErrInvariant
		}
		seen[p.ID] = true
		ids[i] = p.ID
	}
	totals, err := s.engagements(ids, viewer)
	if err != nil {
		return nil, err
	}
	for i, id := range ids {
		posts[i].Engagement = totals[id]
	}
	return posts, nil
}

func (s Systems) Feed() ([]Post, error) {
	query := NewsQuery()
	posts, err := s.repo.QueryPosts(query)
	if err != nil {
		return nil, err
	}
	if !assert.Check(s.ctx, len(posts) <= query.Limit, "feed respects limit") {
		return nil, assert.ErrInvariant
	}
	seen := make(map[PostID]bool, len(posts))
	for i, post := range posts {
		if !s.checkPost(post) || !assert.Check(s.ctx, !seen[post.ID], "feed posts are unique") ||
			!assert.Check(s.ctx, slices.Contains(post.Tags, NewsTag), "feed contains only news") {
			return nil, assert.ErrInvariant
		}
		if i > 0 && !assert.Check(s.ctx,
			posts[i-1].CreatedAt.UnixMilli() >= post.CreatedAt.UnixMilli(), "newest feed first") {
			return nil, assert.ErrInvariant
		}
		seen[post.ID] = true
	}
	return posts, nil
}

func (s Systems) authorizePost(author UserID, news bool) error {
	admin, err := s.IsAdmin(author)
	if err != nil {
		return err
	}
	if news && !admin {
		return ErrNotAdmin
	}
	return nil
}

func (s Systems) CreatePost(author UserID, command CommandID, draft PostDraft) error {
	if !command.valid() {
		return ErrInvalidInput
	}
	if err := s.authorizePost(author, slices.Contains(draft.Tags, NewsTag)); err != nil {
		return err
	}
	content, images, err := draft.prepare()
	if err != nil {
		return err
	}
	now := s.clock().UTC()
	content.UpdatedAt = now
	p := Post{ID: PostID("post:" + command.entityID(author)), Content: content,
		Authorship: Authorship{AuthorID: author, CreatedAt: now}}
	if !s.checkPost(p) {
		return assert.ErrInvariant
	}
	if err := s.repo.SavePost(p, "", images); !errors.Is(err, ErrConflict) {
		return err
	}
	stored, _, err := s.loadPost(p.ID)
	if err != nil {
		return err
	}
	if stored.AuthorID != author || stored.Title != p.Title || stored.Body != p.Body ||
		stored.Media != p.Media || stored.Slug != p.Slug || !slices.Equal(stored.Tags, p.Tags) {
		return ErrConflict
	}
	return nil
}

func (s Systems) EditPostContent(author UserID, id PostID, draft PostDraft) error {
	p, version, err := s.loadPost(id)
	if err != nil {
		return err
	}
	if p.AuthorID != author {
		return ErrNotAuthor
	}
	news := slices.Contains(p.Tags, NewsTag)
	if news != slices.Contains(draft.Tags, NewsTag) {
		return ErrInvalidInput
	}
	if err := s.authorizePost(author, news); err != nil {
		return err
	}
	content, images, err := draft.prepare()
	if err != nil {
		return err
	}
	p.Content = content
	p.UpdatedAt = s.clock().UTC()
	if !s.checkPost(p) {
		return assert.ErrInvariant
	}
	// A replay against a newer version could overwrite someone else's edit.
	return s.repo.SavePost(p, version, images)
}

func (s Systems) loadPost(id PostID) (Post, Version, error) {
	if !ValidID(PostKind, string(id)) {
		return Post{}, "", ErrInvalidInput
	}
	p, version, err := s.repo.LoadPost(id)
	if err != nil {
		return Post{}, "", err
	}
	if !assert.Check(s.ctx, p.ID == id, "post matches requested identity") ||
		!assert.Check(s.ctx, version != "", "stored post has a version") || !s.checkPost(p) {
		return Post{}, "", assert.ErrInvariant
	}
	return p, version, nil
}

func (s Systems) checkSummary(p PostSummary) bool {
	return assert.Check(s.ctx, ValidID(PostKind, string(p.ID)), "post has a typed ID") &&
		assert.Check(s.ctx, ValidID("user", string(p.AuthorID)), "post has an author") &&
		assert.Check(s.ctx, !p.CreatedAt.IsZero(), "post has a creation time") &&
		assert.Check(s.ctx, p.validMedia(), "post has at most one valid media type") &&
		assert.Check(s.ctx, validText(p.Title, maxTitleBytes), "post has a bounded title") &&
		assert.Check(s.ctx, validTags(p.Tags), "post has ordered public tags or only news")
}

func (s Systems) checkPost(p Post) bool {
	summary := PostSummary{Authorship: p.Authorship, ID: p.ID, Title: p.Title,
		Tags: p.Tags, Media: p.Media}
	return s.checkSummary(summary) &&
		assert.Check(s.ctx, !p.UpdatedAt.IsZero(), "post has an update time") &&
		assert.Check(s.ctx, p.validBody(), "regular posts have text and captions are bounded") &&
		assert.Check(s.ctx, len(p.Slug) <= maxSlugBytes, "post has a bounded slug") &&
		assert.Check(s.ctx, utf8.ValidString(p.Slug), "slug is valid UTF-8")
}
