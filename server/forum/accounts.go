package forum

import (
	"errors"
	"strings"

	"forumapp/internal/assert"

	"golang.org/x/crypto/bcrypt"
)

type Registration struct {
	Username string
	Email    string
	Password string
}

const maxPasswordBytes = 72 // bcrypt input limit

func (s Systems) Register(cmd Registration) error {
	id := NewUserID(cmd.Username)
	if !validAccount(id, cmd.Email) ||
		len(cmd.Password) == 0 || len(cmd.Password) > maxPasswordBytes {
		return ErrInvalidInput
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(cmd.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	user := User{ID: id, Email: cmd.Email, PasswordHash: string(hash), CreatedAt: s.clock().UTC()}
	if !s.checkUser(user) {
		return assert.ErrInvariant
	}
	err = s.repo.CreateUser(user)
	if errors.Is(err, ErrConflict) {
		return ErrUserExists
	}
	return err
}

func (s Systems) Authenticate(id UserID, password string) (UserID, error) {
	if len(password) == 0 || len(password) > maxPasswordBytes {
		return "", ErrInvalidInput
	}
	u, err := s.account(id)
	if err != nil {
		return "", err
	}
	err = bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return "", ErrInvalidInput
	}
	if err != nil {
		return "", err
	}
	return u.ID, nil
}

func (s Systems) IsAdmin(id UserID) (bool, error) {
	u, err := s.account(id)
	if err != nil {
		return false, err
	}
	return u.Admin, nil
}

func validAccount(id UserID, email string) bool {
	name := UserNameFromID(id)
	return ValidID("user", string(id)) && len(name) <= 255 && strings.TrimSpace(name) == name &&
		name != "." && name != ".." && !strings.Contains(name, ":") &&
		validText(email, 320) && strings.Contains(email, "@")
}

func validHash(hash string) bool {
	// A corrupt cost field must not turn a login into unbounded CPU work.
	if len(hash) != 60 {
		return false
	}
	cost, err := bcrypt.Cost([]byte(hash))
	return err == nil && cost <= 14
}

func (s Systems) account(id UserID) (*User, error) {
	if !ValidID("user", string(id)) {
		return nil, ErrInvalidInput
	}
	u, err := s.repo.GetUserByID(id)
	if err != nil {
		return nil, err
	}
	if !assert.Check(s.ctx, u != nil, "account read returned a user") ||
		!assert.Check(s.ctx, u.ID == id, "account matches requested identity") ||
		!s.checkUser(*u) {
		return nil, assert.ErrInvariant
	}
	return u, nil
}

func (s Systems) checkUser(u User) bool {
	return assert.Check(s.ctx, validAccount(u.ID, u.Email), "account has a valid identity") &&
		assert.Check(s.ctx, !u.CreatedAt.IsZero(), "account has a creation time") &&
		assert.Check(s.ctx, validHash(u.PasswordHash), "account has a bounded password hash")
}
