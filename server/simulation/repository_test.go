package simulation_test

import (
	"cmp"
	"context"
	"io"
	"slices"
	"strconv"
	"time"

	"forumapp/forum"
)

type ballot struct {
	user   forum.UserID
	target forum.ResourceRef
}
type record struct {
	vote     forum.Vote
	revision int
}

func versionOf(revision int) forum.Version {
	if revision == 0 {
		return ""
	}
	return forum.Version(strconv.Itoa(revision))
}

// Only the current HTTP request sees these faults.
type faults struct {
	offline   bool
	readDelay time.Duration
	interrupt bool
	loseAck   bool
	conflicts int
	compete   func()
}

type disk struct {
	faults
	now       time.Time
	users     map[forum.UserID]forum.User
	posts     map[forum.PostID]forum.Post
	images    map[forum.PostID]forum.PostImages
	revisions map[forum.PostID]int
	comments  map[forum.CommentID]forum.Comment
	votes     map[ballot]record
}

func (d *disk) CreateUser(u forum.User) error {
	if err := d.beforeWrite(); err != nil {
		return err
	}
	if _, exists := d.users[u.ID]; exists {
		return forum.ErrConflict
	}
	d.users[u.ID] = u
	return d.committed()
}

func (d *disk) GetUserByID(id forum.UserID) (*forum.User, error) {
	if err := d.read(); err != nil {
		return nil, err
	}
	u, ok := d.users[id]
	if !ok {
		return nil, forum.ErrNotFound
	}
	return &u, nil
}

func (d *disk) SavePost(p forum.Post, version forum.Version, images forum.PostImages) error {
	if err := d.beforeWrite(); err != nil {
		return err
	}
	if version != versionOf(d.revisions[p.ID]) {
		return forum.ErrConflict
	}
	d.revisions[p.ID]++
	d.posts[p.ID] = p
	d.images[p.ID] = images
	return d.committed()
}

func (d *disk) LoadImage(id forum.PostID, version forum.Version, thumbnail bool) ([]byte, error) {
	if err := d.read(); err != nil {
		return nil, err
	}
	if versionOf(d.revisions[id]) != version {
		return nil, forum.ErrConflict
	}
	if thumbnail {
		return d.images[id].Thumbnail, nil
	}
	return d.images[id].Original, nil
}

func (d *disk) LoadPost(id forum.PostID) (forum.Post, forum.Version, error) {
	if err := d.read(); err != nil {
		return forum.Post{}, "", err
	}
	p, ok := d.posts[id]
	if !ok {
		return forum.Post{}, "", forum.ErrNotFound
	}
	return p, versionOf(d.revisions[id]), nil
}

func (d *disk) Engagements(
	posts []forum.PostID, viewer forum.UserID,
) (map[forum.PostID]forum.Engagement, error) {
	if err := d.read(); err != nil {
		return nil, err
	}
	totals := make(map[forum.PostID]forum.Engagement, len(posts))
	for _, id := range posts {
		if _, exists := d.posts[id]; exists {
			totals[id] = forum.Engagement{}
		}
	}
	for _, c := range d.comments {
		if e, ok := totals[c.PostID]; ok {
			e.CommentCount++
			totals[c.PostID] = e
		}
	}
	for key, r := range d.votes {
		id := forum.PostID(key.target.ID)
		e, ok := totals[id]
		if !ok || key.target.Kind != forum.PostKind {
			continue
		}
		if r.vote.Direction == forum.VoteUp {
			e.Upvotes++
		}
		if r.vote.Direction == forum.VoteDown {
			e.Downvotes++
		}
		if key.user == viewer {
			e.ViewerVote = r.vote.Direction
		}
		totals[id] = e
	}
	return totals, nil
}

func (d *disk) CreateComment(c forum.Comment) error {
	if err := d.beforeWrite(); err != nil {
		return err
	}
	if _, exists := d.comments[c.ID]; exists {
		return forum.ErrConflict
	}
	d.comments[c.ID] = c
	return d.committed()
}

func (d *disk) GetComment(id forum.CommentID) (*forum.Comment, error) {
	if err := d.read(); err != nil {
		return nil, err
	}
	c, ok := d.comments[id]
	if !ok {
		return nil, forum.ErrNotFound
	}
	return &c, nil
}

func (d *disk) ListComments(id forum.PostID) ([]forum.Comment, error) {
	if err := d.read(); err != nil {
		return nil, err
	}
	var out []forum.Comment
	for _, c := range d.comments {
		if c.PostID == id {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b forum.Comment) int {
		order := cmp.Compare(a.CreatedAt.UnixMilli(), b.CreatedAt.UnixMilli())
		return cmp.Or(order, cmp.Compare(a.ID, b.ID))
	})
	return out[max(0, len(out)-forum.CommentWindow-1):], nil
}

func (d *disk) LoadVote(
	user forum.UserID, ref forum.ResourceRef,
) (forum.Vote, forum.Version, error) {
	if err := d.read(); err != nil {
		return forum.Vote{}, "", err
	}
	r, ok := d.votes[ballot{user, ref}]
	if !ok {
		return forum.Vote{UserID: user, Resource: ref}, "", nil
	}
	return r.vote, versionOf(r.revision), nil
}

func (d *disk) SaveVote(v forum.Vote, version forum.Version) error {
	if err := d.beforeWrite(); err != nil {
		return err
	}
	key := ballot{v.UserID, v.Resource}
	r := d.votes[key]
	if version != versionOf(r.revision) {
		return forum.ErrConflict
	}
	r.revision++
	// Synthetic conflicts also advance the revision so a retry must reread.
	if d.conflicts > 0 {
		d.conflicts--
		r.vote.UserID, r.vote.Resource = v.UserID, v.Resource
		r.vote.UpdatedAt = v.UpdatedAt
		d.votes[key] = r
		return forum.ErrConflict
	}
	r.vote = v
	d.votes[key] = r
	return d.committed()
}

func (d *disk) read() error {
	if d.offline {
		return io.ErrClosedPipe
	}
	// Advance the application clock, not wall time, up to the per-call timeout.
	const timeout = 5 * time.Second
	d.now = d.now.Add(min(d.readDelay, timeout))
	if d.readDelay >= timeout {
		return context.DeadlineExceeded
	}
	return nil
}

func (d *disk) beforeWrite() error {
	if d.offline || d.interrupt {
		return io.ErrClosedPipe
	}
	// Yield once, before even looking up the current revision. The second
	// request may commit while the first still holds its old version.
	if compete := d.compete; compete != nil {
		d.compete = nil
		compete()
	}
	return nil
}

func (d *disk) committed() error {
	if d.loseAck {
		d.loseAck = false
		return io.ErrUnexpectedEOF
	}
	return nil
}
