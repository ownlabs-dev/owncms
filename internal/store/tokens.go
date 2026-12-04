package store

import (
	"context"
	"errors"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// Token is a user's access token for AI programs and scripts. Hash is the
// hex SHA-256 of the token; the token itself is never stored.
type Token struct {
	ID         string
	UserID     string
	Name       string
	Hash       string
	Access     string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	// ExpiresAt nil means the token never expires.
	ExpiresAt *time.Time
}

var errTokenNotFound = notFoundf("access token not found")

func tokenOf(r tokenRow) Token {
	return Token{ID: r.ID, UserID: r.UserID, Name: r.Name, Hash: r.Hash, Access: r.Access, CreatedAt: r.CreatedAt,
		LastUsedAt: r.LastUsedAt, ExpiresAt: r.ExpiresAt}
}

// CreateToken stores a new token of a user; ID and CreatedAt are set here.
func (s *Store) CreateToken(ctx context.Context, t Token) (Token, error) {
	row := tokenRow{UserID: t.UserID, Name: t.Name, Hash: t.Hash, Access: t.Access, CreatedAt: s.now(), ExpiresAt: secondsPtr(t.ExpiresAt)}
	if err := s.r.tokens.Create(ctx, &row); err != nil {
		if errors.Is(err, ablage.ErrReference) {
			return Token{}, errUserNotFound
		}
		return Token{}, dup(err, conflictf("this access token exists already"))
	}
	return tokenOf(row), nil
}

// Tokens lists a user's tokens in the order they were created.
func (s *Store) Tokens(ctx context.Context, userID string) ([]Token, error) {
	rows, err := s.r.tokens.Find(ctx, ablage.Query{Where: ablage.Eq("user_id", userID), OrderBy: byCreation})
	if err != nil {
		return nil, err
	}
	out := make([]Token, len(rows))
	for i, r := range rows {
		out[i] = tokenOf(r)
	}
	return out, nil
}

// TokenByHash returns the token with the hash.
func (s *Store) TokenByHash(ctx context.Context, hash string) (Token, error) {
	if hash == "" {
		return Token{}, errTokenNotFound
	}
	row, err := s.r.tokens.First(ctx, ablage.Query{Where: ablage.Eq("hash", hash)})
	if err != nil {
		return Token{}, missing(err, errTokenNotFound)
	}
	return tokenOf(row), nil
}

// TouchToken records a use of a token.
func (s *Store) TouchToken(ctx context.Context, id string, at time.Time) error {
	return missing(s.r.tokens.Patch(ctx, id, ablage.Row{"last_used_at": seconds(at)}), errTokenNotFound)
}

// DeleteToken removes a token of a user; a token of another user is not
// found.
func (s *Store) DeleteToken(ctx context.Context, userID, id string) error {
	n, err := s.r.tokens.DeleteWhere(ctx, ablage.And(ablage.Eq("id", id), ablage.Eq("user_id", userID)))
	if err != nil {
		return err
	}
	if n == 0 {
		return errTokenNotFound
	}
	return nil
}
