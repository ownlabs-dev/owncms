package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// Roles of the people who sign in.
const (
	// RoleAdmin manages everything: sites, content types, people, settings.
	RoleAdmin = "admin"
	// RoleEditor writes and publishes entries and media.
	RoleEditor = "editor"
)

// User is a person who signs in to the administration. AuthUserID is their
// sesam user, which holds the password and the sessions.
type User struct {
	ID         string
	Email      string
	AuthUserID string
	Role       string
	CreatedAt  time.Time
	PasswordAt time.Time
	// SitesOnly: the user works only on their sites (UserSites); false:
	// on all of them.
	SitesOnly bool
}

var errUserNotFound = notFoundf("user not found")

func userOf(r userRow) User {
	return User{ID: r.ID, Email: r.Email, AuthUserID: r.AuthUserID, Role: r.Role, CreatedAt: r.CreatedAt, PasswordAt: r.PasswordAt, SitesOnly: r.SitesOnly}
}

// NormalizeEmail is how addresses are stored and compared.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// CountUsers returns how many people can sign in.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	n, err := s.r.users.Count(ctx, ablage.All)
	return int(n), err
}

// CreateUser stores a new user signing in as the sesam user authUserID,
// working on all sites (sites nil) or only on the sites given. With
// firstOnly it refuses when a user exists already, in the same transaction
// (first-run setup).
func (s *Store) CreateUser(ctx context.Context, email, authUserID, role string, sites []string, firstOnly bool) (User, error) {
	if role != RoleAdmin && role != RoleEditor {
		return User{}, invalidf("unknown role %q", role)
	}
	var out User
	err := s.tx(ctx, func(r repos) error {
		if firstOnly {
			n, err := r.users.Count(ctx, ablage.All)
			if err != nil {
				return err
			}
			if n > 0 {
				return conflictf("OwnCMS is set up already; sign in instead")
			}
		}
		now := s.now()
		row := userRow{Email: NormalizeEmail(email), AuthUserID: authUserID, Role: role, CreatedAt: now, PasswordAt: now, SitesOnly: sites != nil}
		if err := r.users.Create(ctx, &row); err != nil {
			if errors.Is(err, ablage.ErrReference) {
				return notFoundf("sign-in user not found")
			}
			return dup(err, conflictf("there is a user with the address %s already", row.Email))
		}
		if err := addUserSites(ctx, r, row.ID, sites); err != nil {
			return err
		}
		out = userOf(row)
		return nil
	})
	return out, err
}

// User returns one user.
func (s *Store) User(ctx context.Context, id string) (User, error) {
	if id == "" {
		return User{}, errUserNotFound
	}
	row, err := s.r.users.Get(ctx, id)
	if err != nil {
		return User{}, missing(err, errUserNotFound)
	}
	return userOf(row), nil
}

// UserByEmail returns the user with the address.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	row, err := s.r.users.First(ctx, ablage.Query{Where: ablage.Eq("email", NormalizeEmail(email))})
	if err != nil {
		return User{}, missing(err, errUserNotFound)
	}
	return userOf(row), nil
}

// UserByAuthUserID returns the user who signs in as the sesam user id.
func (s *Store) UserByAuthUserID(ctx context.Context, id string) (User, error) {
	if id == "" {
		return User{}, errUserNotFound
	}
	row, err := s.r.users.First(ctx, ablage.Query{Where: ablage.Eq("auth_user_id", id)})
	if err != nil {
		return User{}, missing(err, errUserNotFound)
	}
	return userOf(row), nil
}

// SetPasswordAt records that the user's password was just set.
func (s *Store) SetPasswordAt(ctx context.Context, id string) error {
	return missing(s.r.users.Patch(ctx, id, ablage.Row{"password_at": s.now()}), errUserNotFound)
}
