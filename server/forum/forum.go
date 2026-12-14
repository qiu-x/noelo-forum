// Package forum owns account, publishing, discussion and voting rules.
package forum

import (
	"context"
	"time"
)

// Version is an opaque compare-and-swap token. Empty means create only.
type Version string

// Repository commits one entity at a time. Derived components are read-only.
type Repository interface {
	GetUserByID(id UserID) (*User, error)
	CreateUser(user User) error

	LoadPost(id PostID) (Post, Version, error)
	SavePost(post Post, version Version, images PostImages) error
	LoadImage(id PostID, version Version, thumbnail bool) ([]byte, error)
	QueryPosts(query PostQuery) ([]Post, error)
	QuerySummaries(query PostQuery) ([]PostSummary, error)

	GetComment(id CommentID) (*Comment, error)
	ListComments(post PostID) ([]Comment, error)
	CreateComment(comment Comment) error
	Engagements(posts []PostID, viewer UserID) (map[PostID]Engagement, error)

	LoadVote(user UserID, ref ResourceRef) (Vote, Version, error)
	SaveVote(vote Vote, version Version) error
}

type Forum struct {
	repository func(context.Context) Repository
	clock      func() time.Time
	newID      func() string
}

func New(
	repository func(context.Context) Repository, clock func() time.Time, newID func() string,
) Forum {
	return Forum{repository: repository, clock: clock, newID: newID}
}

type Systems struct {
	ctx   context.Context
	repo  Repository
	clock func() time.Time
}

func (f Forum) With(ctx context.Context) Systems {
	return Systems{ctx: ctx, repo: f.repository(ctx), clock: f.clock}
}
