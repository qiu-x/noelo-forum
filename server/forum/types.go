package forum

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	PostKind    = "post"
	CommentKind = "comment"
)

type UserID string
type PostID string
type CommentID string

type VoteDirection uint8

const (
	VoteNone VoteDirection = iota
	VoteUp
	VoteDown
)

// ResourceRef identifies a post or comment
type ResourceRef struct {
	Kind       string // "post" or "comment"
	ID         string // PostID or CommentID, including the type prefix
	ParentPost PostID // Only comments need a link back to the thread.
}

type User struct {
	ID            UserID
	Email         string
	DisplayName   string
	PasswordHash  string
	CreatedAt     time.Time
	EmailVerified bool
	Admin         bool
}

type Authorship struct {
	AuthorID  UserID
	CreatedAt time.Time
}

type Post struct {
	ID PostID
	Authorship
	Content
}

type Content struct {
	Media
	Title     string
	Body      string
	Tags      []string
	Slug      string
	UpdatedAt time.Time
}

type Engagement struct {
	Upvotes      int64
	Downvotes    int64
	CommentCount int64
	ViewerVote   VoteDirection
}

func (e Engagement) Score() int64 { return e.Upvotes - e.Downvotes }

type Comment struct {
	Authorship
	ID       CommentID
	PostID   PostID
	Body     string
	ParentID *CommentID // nil for top-level
}

type Vote struct {
	UserID    UserID
	Resource  ResourceRef
	Direction VoteDirection
	UpdatedAt time.Time
}

func ValidID(kind, id string) bool {
	// Reject invalid UTF-8 before JSON encoding can change a document's identity.
	if len(id) > 1024 || !utf8.ValidString(id) {
		return false
	}
	value, ok := strings.CutPrefix(id, kind+":")
	return ok && value != "" && !strings.ContainsAny(value, "/?#%") &&
		strings.IndexFunc(value, unicode.IsControl) < 0
}

func NewUserID(username string) UserID {
	return UserID("user:" + username)
}

func UserNameFromID(id UserID) string {
	return strings.TrimPrefix(string(id), "user:")
}

func validText(text string, limitBytes int) bool {
	return len(text) <= limitBytes && utf8.ValidString(text) && strings.TrimSpace(text) != ""
}

var (
	ErrUserExists   = errors.New("user already exists")
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrNotAuthor    = errors.New("only the author can edit a post")
	ErrNotAdmin     = errors.New("only admins can publish news")
	ErrInvalidInput = errors.New("invalid input")
)
