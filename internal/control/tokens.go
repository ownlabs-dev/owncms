package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ownlabs-dev/owncms/internal/store"
)

// Access tokens let AI programs and scripts use the administration: as
// "Authorization: Bearer ocm_..." on the administration API (/api/...) and
// its MCP endpoint (/api/mcp). A token acts with exactly the rights of the
// person who made it, narrowed to reading with access "read". Only the
// SHA-256 of a token is stored; the token itself is shown once, when it is
// made. Tokens are managed only by a person signed in with a password,
// never with a token, so a leaked token cannot make itself new ones.

// TokenPrefix starts every access token, so programs that look for leaked
// secrets can find them.
const TokenPrefix = "ocm_"

// MaxTokenDays is the longest expiry that can be chosen for a token, short
// of never.
const MaxTokenDays = 3650

// tokenTouchEvery: a token's last use is written at most this often.
const tokenTouchEvery = time.Minute

// maxNameLen bounds short names such as a token's.
const maxNameLen = 100

// Token is what callers see of an access token; the secret is only shown
// once, in NewToken.
type Token struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Access     string     `json:"access"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	// ExpiresAt is when the token stops working; null means never.
	ExpiresAt *time.Time `json:"expires_at"`
	Expired   bool       `json:"expired"`
}

// NewToken is a freshly made token with its secret.
type NewToken struct {
	Token
	Secret string `json:"token"`
}

func (s *Service) tokenView(t store.Token) Token {
	return Token{ID: t.ID, Name: t.Name, Access: t.Access, CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt,
		ExpiresAt: t.ExpiresAt, Expired: tokenExpired(t, s.now())}
}

func tokenExpired(t store.Token, now time.Time) bool {
	return t.ExpiresAt != nil && !now.Before(*t.ExpiresAt)
}

// shortName checks a short name typed by a person: trimmed, not empty, one
// line, at most maxNameLen characters.
func shortName(v, what string) (string, error) {
	v = strings.TrimSpace(v)
	switch {
	case v == "":
		return "", errorf(Invalid, "enter a name for the %s", what)
	case utf8.RuneCountInString(v) > maxNameLen:
		return "", errorf(Invalid, "the name of the %s may have at most %d characters", what, maxNameLen)
	case strings.ContainsAny(v, "\r\n\t\x00"):
		return "", errorf(Invalid, "the name of the %s must be one line", what)
	}
	return v, nil
}

// Tokens lists the actor's own access tokens.
func (s *Service) Tokens(ctx context.Context, a Actor) ([]Token, error) {
	if err := needSession(a, "managing access tokens"); err != nil {
		return nil, err
	}
	list, err := s.store.Tokens(ctx, a.UserID)
	if err != nil {
		return nil, storeError(err)
	}
	out := make([]Token, len(list))
	for i, t := range list {
		out[i] = s.tokenView(t)
	}
	return out, nil
}

// CreateToken makes an access token for the actor. access is "read" or
// "write"; expiresInDays 0 means the token never expires.
func (s *Service) CreateToken(ctx context.Context, a Actor, name, access string, expiresInDays int) (NewToken, error) {
	if err := needSession(a, "managing access tokens"); err != nil {
		return NewToken{}, err
	}
	name, err := shortName(name, "access token (the program that uses it)")
	if err != nil {
		return NewToken{}, err
	}
	if access == "" {
		access = "write"
	}
	if access != "read" && access != "write" {
		return NewToken{}, errorf(Invalid, "access must be \"read\" or \"write\"")
	}
	if expiresInDays < 0 || expiresInDays > MaxTokenDays {
		return NewToken{}, errorf(Invalid, "a token can expire after 1 to %d days; leave the expiry out for one that never expires", MaxTokenDays)
	}
	var expires *time.Time
	if expiresInDays > 0 {
		at := s.now().Add(time.Duration(expiresInDays) * 24 * time.Hour)
		expires = &at
	}
	secret := TokenPrefix + randomString(32)
	t, err := s.store.CreateToken(ctx, store.Token{UserID: a.UserID, Name: name, Hash: sha256Hex(secret), Access: access, ExpiresAt: expires})
	if err != nil {
		return NewToken{}, storeError(err)
	}
	lifetime := "never expires"
	if expiresInDays > 0 {
		lifetime = fmt.Sprintf("expires after %d days", expiresInDays)
	}
	s.recordAbout(ctx, a, "token.create", store.TargetToken, t.ID, name, fmt.Sprintf("%s access, %s", access, lifetime))
	return NewToken{Token: s.tokenView(t), Secret: secret}, nil
}

// DeleteToken revokes one of the actor's own tokens; it stops working at
// once.
func (s *Service) DeleteToken(ctx context.Context, a Actor, id string) error {
	if err := needSession(a, "managing access tokens"); err != nil {
		return err
	}
	list, err := s.store.Tokens(ctx, a.UserID)
	if err != nil {
		return storeError(err)
	}
	for _, t := range list {
		if t.ID != id {
			continue
		}
		if err := s.store.DeleteToken(ctx, a.UserID, t.ID); err != nil {
			return storeError(err)
		}
		s.record(ctx, a, "token.delete", t.Name, "")
		return nil
	}
	return errorf(NotFound, "access token not found")
}

// TokenActor returns the actor of an access token: the person who made it,
// read-only for a token with access "read". A revoked or expired token, or
// one of a removed person, is Unauthenticated.
func (s *Service) TokenActor(ctx context.Context, token string) (Actor, error) {
	invalid := errorf(Unauthenticated, "the access token is not valid")
	if !strings.HasPrefix(token, TokenPrefix) || len(token) > 128 {
		return Actor{}, invalid
	}
	t, err := s.store.TokenByHash(ctx, sha256Hex(token))
	if errors.Is(err, store.ErrNotFound) {
		return Actor{}, invalid
	}
	if err != nil {
		return Actor{}, storeError(err)
	}
	now := s.now()
	if tokenExpired(t, now) {
		return Actor{}, invalid
	}
	u, err := s.store.User(ctx, t.UserID)
	if errors.Is(err, store.ErrNotFound) {
		return Actor{}, invalid
	}
	if err != nil {
		return Actor{}, storeError(err)
	}
	if t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) >= tokenTouchEvery || now.Before(*t.LastUsedAt) {
		if err := s.store.TouchToken(ctx, t.ID, now); err != nil && !errors.Is(err, store.ErrNotFound) {
			slog.Warn("could not record the use of an access token", "err", err)
		}
	}
	// The token acts as its person, with their role and sites as they are
	// now.
	a, err := s.userActor(ctx, u, ViaToken)
	if err != nil {
		return Actor{}, err
	}
	a.ReadOnly, a.tokenName = t.Access != "write", t.Name
	return a, nil
}
