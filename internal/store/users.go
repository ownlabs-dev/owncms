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
	// PasswordChange: the password was set by an admin and must be
	// changed before anything else.
	PasswordChange bool
}

var errUserNotFound = notFoundf("user not found")

func userOf(r userRow) User {
	return User{ID: r.ID, Email: r.Email, AuthUserID: r.AuthUserID, Role: r.Role, CreatedAt: r.CreatedAt, PasswordAt: r.PasswordAt, SitesOnly: r.SitesOnly, PasswordChange: r.PasswordChange}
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

// Users lists everyone who can sign in, in the order they were added.
func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.r.users.Find(ctx, ablage.Query{OrderBy: byCreation})
	if err != nil {
		return nil, err
	}
	out := make([]User, len(rows))
	for i, r := range rows {
		out[i] = userOf(r)
	}
	return out, nil
}

// SetPasswordChange records whether the user must change their password
// before anything else.
func (s *Store) SetPasswordChange(ctx context.Context, id string, required bool) error {
	return missing(s.r.users.Patch(ctx, id, ablage.Row{"password_change": required}), errUserNotFound)
}

// errLastAdmin keeps one admin who works on all sites.
var errLastAdmin = conflictf("there has to be at least one administrator of all sites; make someone else one first")

// keepInstanceAdmin fails unless an admin of all sites is left, inside the
// transaction of a change.
func keepInstanceAdmin(ctx context.Context, r repos) error {
	n, err := r.users.Count(ctx, ablage.And(ablage.Eq("role", RoleAdmin), ablage.Eq("sites_only", false)))
	if err != nil {
		return err
	}
	if n == 0 {
		return errLastAdmin
	}
	return nil
}

// SetUserAccess changes a user's role and sites (nil: all sites) in one
// transaction; the last admin of all sites stays one.
func (s *Store) SetUserAccess(ctx context.Context, id, role string, sites []string) (User, error) {
	if role != RoleAdmin && role != RoleEditor {
		return User{}, invalidf("unknown role %q", role)
	}
	var out User
	err := s.tx(ctx, func(r repos) error {
		if err := r.users.Patch(ctx, id, ablage.Row{"role": role, "sites_only": sites != nil}); err != nil {
			return missing(err, errUserNotFound)
		}
		if _, err := r.userSites.DeleteWhere(ctx, ablage.Eq("user_id", id)); err != nil {
			return err
		}
		if err := addUserSites(ctx, r, id, sites); err != nil {
			return err
		}
		if err := keepInstanceAdmin(ctx, r); err != nil {
			return err
		}
		row, err := r.users.Get(ctx, id)
		if err != nil {
			return err
		}
		out = userOf(row)
		return nil
	})
	return out, err
}

// DeleteUser removes a user with their tokens and sites; the last admin
// of all sites stays.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	return s.tx(ctx, func(r repos) error {
		n, err := r.users.DeleteWhere(ctx, ablage.Eq("id", id))
		if err != nil {
			return err
		}
		if n == 0 {
			return errUserNotFound
		}
		return keepInstanceAdmin(ctx, r)
	})
}
