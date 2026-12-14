package storage

import (
	"context"
	"errors"
	"time"

	"forumapp/forum"
)

// Internal document types (not exposed to handlers)

type baseDoc struct {
	ID   string `json:"_id"`            //nolint:tagliatelle // CouchDB reserves _id.
	Rev  string `json:"_rev,omitempty"` //nolint:tagliatelle // CouchDB requires _rev for updates.
	Type string `json:"docType"`
}

type userDoc struct {
	baseDoc
	Email         string    `json:"email"`
	DisplayName   string    `json:"displayName"`
	PasswordHash  string    `json:"passwordHash"`
	CreatedAt     time.Time `json:"createdAt"`
	EmailVerified bool      `json:"emailVerified"`
	Admin         bool      `json:"admin,omitempty"`
}

type postDoc struct {
	baseDoc
	AuthorID  forum.UserID `json:"authorId"`
	Title     string       `json:"title"`
	Body      string       `json:"body"`
	Link      string       `json:"link,omitempty"`
	ImageHash string       `json:"imageHash,omitempty"`
	//nolint:tagliatelle // CouchDB reserves _attachments.
	Attachments map[string]attachment `json:"_attachments,omitempty"`
	Tags        []string              `json:"tags,omitempty"`
	Slug        string                `json:"slug,omitempty"`
	CreatedAt   time.Time             `json:"createdAt"`
	UpdatedAt   time.Time             `json:"updatedAt"`
}

type commentDoc struct {
	baseDoc
	PostID    forum.PostID     `json:"postId"`
	AuthorID  forum.UserID     `json:"authorId"`
	Body      string           `json:"body"`
	CreatedAt time.Time        `json:"createdAt"`
	ParentID  *forum.CommentID `json:"parentId,omitempty"`
}

type voteDoc struct {
	baseDoc
	UserID    forum.UserID        `json:"userId"`
	Resource  forum.ResourceRef   `json:"resource"`
	Direction forum.VoteDirection `json:"direction"`
	UpdatedAt time.Time           `json:"updatedAt"`
}

func (tx *repository) CreateUser(u forum.User) error {
	return tx.put(&userDoc{baseDoc: baseDoc{ID: string(u.ID), Type: "user"}, Email: u.Email,
		DisplayName: u.DisplayName, PasswordHash: u.PasswordHash,
		CreatedAt: u.CreatedAt, EmailVerified: u.EmailVerified})
}

func (d userDoc) user() *forum.User {
	return &forum.User{ID: forum.UserID(d.ID), Email: d.Email, PasswordHash: d.PasswordHash,
		DisplayName: d.DisplayName, EmailVerified: d.EmailVerified, CreatedAt: d.CreatedAt,
		Admin: d.Admin}
}

// SetAdmin is an operator command, deliberately outside the web repository interface.
func (s *Store) SetAdmin(ctx context.Context, id forum.UserID, admin bool) error {
	tx := repository{Store: s, ctx: ctx}
	var doc userDoc
	if err := tx.get("user", string(id), &doc); err != nil {
		return err
	}
	if doc.Admin == admin {
		return nil
	}
	doc.Admin = admin
	return tx.put(&doc)
}

func (tx *repository) GetUserByID(id forum.UserID) (*forum.User, error) {
	var doc userDoc
	if err := tx.get("user", string(id), &doc); err != nil {
		return nil, err
	}
	return doc.user(), nil
}

func (tx *repository) SavePost(p forum.Post, version forum.Version, images forum.PostImages) error {
	return tx.put(&postDoc{baseDoc: baseDoc{ID: string(p.ID), Type: "post", Rev: string(version)},
		AuthorID: p.AuthorID, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		Link: p.Link, ImageHash: p.ImageHash, Attachments: attachments(images),
		Title: p.Title, Body: p.Body, Tags: p.Tags, Slug: p.Slug})
}

func (d postDoc) post() forum.Post {
	return forum.Post{
		ID:         forum.PostID(d.ID),
		Authorship: forum.Authorship{AuthorID: d.AuthorID, CreatedAt: d.CreatedAt},
		Content: forum.Content{
			Media: forum.Media{Link: d.Link, ImageHash: d.ImageHash},
			Title: d.Title, Body: d.Body, Tags: d.Tags, Slug: d.Slug, UpdatedAt: d.UpdatedAt,
		},
	}
}

func (tx *repository) LoadPost(id forum.PostID) (forum.Post, forum.Version, error) {
	var doc postDoc
	if err := tx.get("post", string(id), &doc); err != nil {
		return forum.Post{}, "", err
	}
	return doc.post(), forum.Version(doc.Rev), nil
}

func (tx *repository) CreateComment(c forum.Comment) error {
	return tx.put(&commentDoc{baseDoc: baseDoc{ID: string(c.ID), Type: "comment"}, PostID: c.PostID,
		AuthorID: c.AuthorID, CreatedAt: c.CreatedAt, ParentID: c.ParentID, Body: c.Body})
}

func (d commentDoc) comment() forum.Comment {
	return forum.Comment{ID: forum.CommentID(d.ID), PostID: d.PostID,
		Body: d.Body, ParentID: d.ParentID,
		Authorship: forum.Authorship{AuthorID: d.AuthorID, CreatedAt: d.CreatedAt}}
}

func (tx *repository) GetComment(id forum.CommentID) (*forum.Comment, error) {
	var doc commentDoc
	if err := tx.get("comment", string(id), &doc); err != nil {
		return nil, err
	}
	c := doc.comment()
	return &c, nil
}

func voteID(user forum.UserID, ref forum.ResourceRef) string {
	return "vote:" + string(user) + ":" + ref.ID
}

func (tx *repository) LoadVote(
	user forum.UserID, ref forum.ResourceRef,
) (forum.Vote, forum.Version, error) {
	var doc voteDoc
	err := tx.get("vote", voteID(user, ref), &doc)
	if errors.Is(err, forum.ErrNotFound) {
		return forum.Vote{UserID: user, Resource: ref}, "", nil
	}
	if err != nil {
		return forum.Vote{}, "", err
	}
	vote := forum.Vote{UserID: doc.UserID, Resource: doc.Resource,
		Direction: doc.Direction, UpdatedAt: doc.UpdatedAt}
	return vote, forum.Version(doc.Rev), nil
}

func (tx *repository) SaveVote(v forum.Vote, version forum.Version) error {
	return tx.put(&voteDoc{
		baseDoc: baseDoc{ID: voteID(v.UserID, v.Resource), Type: "vote", Rev: string(version)},
		UserID:  v.UserID, Resource: v.Resource, Direction: v.Direction, UpdatedAt: v.UpdatedAt})
}
