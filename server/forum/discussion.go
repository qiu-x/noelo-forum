package forum

import (
	"errors"
	"slices"

	"forumapp/internal/assert"
)

const (
	CommentWindow   = 500
	maxCommentBytes = 8 << 10
)

type Discussion struct {
	Post
	Engagement
	Replies   []Reply
	Truncated bool
}

type Reply struct {
	Comment
	Depth int
}

func (s Systems) PostEngagement(id PostID, viewer UserID) (Engagement, error) {
	if !ValidID(PostKind, string(id)) {
		return Engagement{}, ErrInvalidInput
	}
	totals, err := s.engagements([]PostID{id}, viewer)
	return totals[id], err
}

func (s Systems) Thread(id PostID, viewer UserID) (*Discussion, error) {
	p, _, err := s.loadPost(id)
	if err != nil {
		return nil, err
	}
	totals, err := s.PostEngagement(id, viewer)
	if err != nil {
		return nil, err
	}
	comments, err := s.repo.ListComments(id)
	if err != nil {
		return nil, err
	}
	// Comments are append-only. The later read may include concurrent writes.
	// One extra row distinguishes a full thread from a truncated window.
	if !assert.Check(s.ctx, len(comments) <= CommentWindow+1, "comment query respects window") ||
		!assert.Check(s.ctx, int64(len(comments)) >= min(totals.CommentCount, CommentWindow+1),
			"comment query includes the counted rows") {
		return nil, assert.ErrInvariant
	}
	truncated := len(comments) > CommentWindow
	if truncated {
		comments = comments[1:]
	}
	replies, err := s.orderReplies(id, comments, truncated)
	if err != nil {
		return nil, err
	}
	return &Discussion{Post: p, Engagement: totals, Replies: replies, Truncated: truncated}, nil
}

func (s Systems) GetComment(id CommentID) (*Comment, error) {
	if !ValidID(CommentKind, string(id)) {
		return nil, ErrInvalidInput
	}
	c, err := s.repo.GetComment(id)
	if err != nil {
		return nil, err
	}
	if !assert.Check(s.ctx, c != nil, "comment read returned a comment") ||
		!assert.Check(s.ctx, c.ID == id, "comment matches requested identity") ||
		!s.checkComment(*c) {
		return nil, assert.ErrInvariant
	}
	return c, nil
}

type CommentCommand struct {
	ID     CommandID
	Post   PostID
	Parent *CommentID
	Body   string
}

func (s Systems) AddComment(author UserID, cmd CommentCommand) error {
	if !cmd.ID.valid() || !validText(cmd.Body, maxCommentBytes) {
		return ErrInvalidInput
	}
	if _, err := s.account(author); err != nil {
		return err
	}
	if _, _, err := s.loadPost(cmd.Post); err != nil {
		return err
	}
	id := CommentID("comment:" + cmd.ID.entityID(author))
	if cmd.Parent != nil {
		if *cmd.Parent == id {
			return ErrConflict
		}
		original, err := s.GetComment(*cmd.Parent)
		if err != nil {
			return err
		}
		if original.PostID != cmd.Post {
			return ErrInvalidInput
		}
	}
	c := Comment{ID: id, PostID: cmd.Post,
		Body: cmd.Body, ParentID: cmd.Parent,
		Authorship: Authorship{AuthorID: author, CreatedAt: s.clock().UTC()}}
	if !s.checkComment(c) {
		return assert.ErrInvariant
	}
	if err := s.repo.CreateComment(c); !errors.Is(err, ErrConflict) {
		return err
	}
	stored, err := s.GetComment(c.ID)
	if err != nil {
		return err
	}
	if stored.AuthorID != author || stored.PostID != cmd.Post || stored.Body != cmd.Body {
		return ErrConflict
	}
	if (stored.ParentID == nil) != (cmd.Parent == nil) {
		return ErrConflict
	}
	if cmd.Parent != nil && *stored.ParentID != *cmd.Parent {
		return ErrConflict
	}
	return nil
}

func (s Systems) engagements(ids []PostID, viewer UserID) (map[PostID]Engagement, error) {
	if len(ids) == 0 {
		return map[PostID]Engagement{}, nil
	}
	totals, err := s.repo.Engagements(ids, viewer)
	if err != nil {
		return nil, err
	}
	if !assert.Check(s.ctx, len(totals) == len(ids), "one aggregate per post") {
		return nil, assert.ErrInvariant
	}
	for _, id := range ids {
		e, found := totals[id]
		if !assert.Check(s.ctx, found, "aggregate matches requested post") ||
			!assert.Check(s.ctx, e.Upvotes >= 0, "upvotes are nonnegative") ||
			!assert.Check(s.ctx, e.Downvotes >= 0, "downvotes are nonnegative") ||
			!assert.Check(s.ctx, e.CommentCount >= 0, "comment count is nonnegative") ||
			!assert.Check(s.ctx, e.ViewerVote <= VoteDown, "valid viewer vote") ||
			!assert.Check(s.ctx, viewer != "" || e.ViewerVote == VoteNone, "guest has no vote") ||
			!assert.Check(s.ctx, e.ViewerVote != VoteUp || e.Upvotes > 0, "upvote counted") ||
			!assert.Check(s.ctx, e.ViewerVote != VoteDown || e.Downvotes > 0, "downvote counted") {
			return nil, assert.ErrInvariant
		}
	}
	return totals, nil
}

func (s Systems) checkComment(c Comment) bool {
	if c.ParentID != nil {
		if !assert.Check(s.ctx, ValidID(CommentKind, string(*c.ParentID)), "reply has parent ID") ||
			!assert.Check(s.ctx, *c.ParentID != c.ID, "comment cannot reply to itself") {
			return false
		}
	}
	return assert.Check(s.ctx, ValidID(CommentKind, string(c.ID)), "comment has a typed ID") &&
		assert.Check(s.ctx, ValidID(PostKind, string(c.PostID)), "comment belongs to a post") &&
		assert.Check(s.ctx, ValidID("user", string(c.AuthorID)), "comment has an author") &&
		assert.Check(s.ctx, !c.CreatedAt.IsZero(), "comment has a timestamp") &&
		assert.Check(s.ctx, validText(c.Body, maxCommentBytes), "comment has bounded content")
}

// Keep indices on the stack so traversal is bounded even for deep chains.
func (s Systems) orderReplies(post PostID, comments []Comment, truncated bool) ([]Reply, error) {
	children := make(map[CommentID][]int, len(comments)+1)
	for i, c := range comments {
		if i > 0 && !assert.Check(s.ctx,
			comments[i-1].CreatedAt.UnixMilli() <= c.CreatedAt.UnixMilli(), "oldest reply first") {
			return nil, assert.ErrInvariant
		}
		_, duplicate := children[c.ID]
		if !s.checkComment(c) || !assert.Check(s.ctx, !duplicate, "comment appears once") ||
			!assert.Check(s.ctx, c.PostID == post, "comment belongs to the requested thread") {
			return nil, assert.ErrInvariant
		}
		children[c.ID] = nil
	}
	for i, c := range slices.Backward(comments) {
		var parent CommentID
		if c.ParentID != nil {
			_, present := children[*c.ParentID]
			if !assert.Check(s.ctx, present || truncated, "complete thread contains every parent") {
				return nil, assert.ErrInvariant
			}
			if present {
				parent = *c.ParentID
			}
		}
		children[parent] = append(children[parent], i)
	}
	stack := children[""]
	depth := make([]int, len(comments))
	ordered := make([]Reply, 0, len(comments))
	for len(stack) > 0 && len(ordered) < len(comments) {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		ordered = append(ordered, Reply{Comment: comments[i], Depth: depth[i]})
		for _, child := range children[comments[i].ID] {
			depth[child] = depth[i] + 1
			stack = append(stack, child)
		}
	}
	if !assert.Check(s.ctx, len(ordered) == len(comments), "every reply reachable from a root") ||
		!assert.Check(s.ctx, len(stack) == 0, "no extra replies after traversal") {
		return nil, assert.ErrInvariant
	}
	return ordered, nil
}
