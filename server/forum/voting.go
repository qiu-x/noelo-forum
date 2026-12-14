package forum

import (
	"errors"

	"forumapp/internal/assert"
)

const voteAttempts = 3

func ParseVote(sign string) (VoteDirection, error) {
	if sign == "+" {
		return VoteUp, nil
	}
	if sign == "-" {
		return VoteDown, nil
	}
	if sign == "0" {
		return VoteNone, nil
	}
	return VoteNone, ErrInvalidInput
}

func (s Systems) SetPostVote(user UserID, post PostID, dir VoteDirection) error {
	if _, _, err := s.loadPost(post); err != nil {
		return err
	}
	return s.setVote(user, ResourceRef{Kind: PostKind, ID: string(post)}, dir)
}

func (s Systems) SetCommentVote(user UserID, comment CommentID, dir VoteDirection) error {
	c, err := s.GetComment(comment)
	if err != nil {
		return err
	}
	ref := ResourceRef{Kind: CommentKind, ID: string(comment), ParentPost: c.PostID}
	return s.setVote(user, ref, dir)
}

func (s Systems) setVote(user UserID, ref ResourceRef, dir VoteDirection) error {
	if dir > VoteDown {
		return ErrInvalidInput
	}
	if _, err := s.account(user); err != nil {
		return err
	}
	for range voteAttempts {
		vote, version, err := s.repo.LoadVote(user, ref)
		if err != nil {
			return err
		}
		if !assert.Check(s.ctx, vote.UserID == user, "vote belongs to requested voter") ||
			!assert.Check(s.ctx, vote.Resource == ref, "vote belongs to requested target") ||
			!assert.Check(s.ctx, version != "" || vote.Direction == VoteNone, "new vote neutral") ||
			!assert.Check(s.ctx, version != "" || vote.UpdatedAt.IsZero(), "new vote undated") {
			return assert.ErrInvariant
		}
		if version != "" && !s.checkVote(vote) {
			return assert.ErrInvariant
		}
		if vote.Direction == dir {
			return nil
		}
		vote.Direction, vote.UpdatedAt = dir, s.clock().UTC()
		if !s.checkVote(vote) {
			return assert.ErrInvariant
		}
		err = s.repo.SaveVote(vote, version)
		if !errors.Is(err, ErrConflict) {
			return err
		}
	}
	return ErrConflict
}

func (s Systems) checkVote(v Vote) bool {
	return assert.Check(s.ctx, ValidID("user", string(v.UserID)), "vote has a voter") &&
		assert.Check(s.ctx, ValidID(v.Resource.Kind, v.Resource.ID), "vote ID matches kind") &&
		assert.Check(s.ctx, v.Direction <= VoteDown, "vote direction is valid") &&
		assert.Check(s.ctx, !v.UpdatedAt.IsZero(), "stored vote has a timestamp")
}
