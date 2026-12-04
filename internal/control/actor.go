package control

import (
	"context"
	"slices"

	"github.com/ownlabs-dev/owncms/internal/store"
)

// How an actor authenticated.
const (
	ViaSession = "session"
	ViaToken   = "token"
	ViaSystem  = "system"
)

// Actor is who performs an operation. Front doors get one from
// SessionActor or TokenActor; the zero Actor may do nothing.
//
// People have a role: admins manage everything, editors write and publish
// entries and media. Both work on all sites or only on some (AllSites
// false, the sites in sites); other sites answer "not found", and
// everything about the instance itself (people, creating and deleting
// sites, the activity log) stays with admins of all sites.
//
// An access token acts with exactly the rights of the person who made it,
// narrowed to reading with access "read": an AI program is not trusted
// less or more than its person, and every change it makes is recorded with
// its token's name.
type Actor struct {
	// UserID is the person's id; Name their e-mail address.
	UserID string
	Name   string
	Role   string
	// AllSites: the actor works on every site; false: only on sites.
	AllSites bool
	// ReadOnly: an access token with access "read"; it may look but not
	// change anything.
	ReadOnly bool
	Via      string // "session" | "token" | "system"

	sessionID string // sesam's id of the session, to keep it on password change
	tokenName string // for the activity log
	sites     []string
	// passwordChange: signed in with a password an admin set; nothing but
	// changing it (and seeing who is signed in) works until then.
	passwordChange bool
}

// System is OwnCMS itself, e.g. a background loop.
var System = Actor{Name: "system", Role: store.RoleAdmin, AllSites: true, Via: ViaSystem}

// userActor is the actor of user u signed in through via; one limited to
// some sites gets them loaded.
func (s *Service) userActor(ctx context.Context, u store.User, via string) (Actor, error) {
	a := Actor{UserID: u.ID, Name: u.Email, Role: u.Role, AllSites: !u.SitesOnly, Via: via}
	if u.SitesOnly {
		m, err := s.store.UserSites(ctx, u.ID)
		if err != nil {
			return Actor{}, storeError(err)
		}
		a.sites = m[u.ID]
	}
	return a, nil
}

// seesSite: the actor may see the site with the id and work on it.
func (a Actor) seesSite(id string) bool {
	return a.authenticated() && (a.AllSites || slices.Contains(a.sites, id))
}

// visibleSites is nil when the actor sees every site, else the ids it
// sees.
func (a Actor) visibleSites() []string {
	if a.AllSites {
		return nil
	}
	return append([]string{}, a.sites...)
}

func (a Actor) authenticated() bool {
	switch a.Via {
	case ViaSession, ViaToken:
		return a.UserID != ""
	case ViaSystem:
		return true
	}
	return false
}

func (a Actor) isAdmin() bool { return a.Role == store.RoleAdmin }

// label names the actor in the activity log and in revisions.
func (a Actor) label() string {
	if a.Via == ViaToken {
		return a.Name + " via token " + a.tokenName
	}
	return a.Name
}

func needAuth(a Actor) error {
	if !a.authenticated() {
		return errorf(Unauthenticated, "please sign in")
	}
	if a.passwordChange {
		return &Error{Kind: Forbidden, Code: CodePasswordChange,
			Msg: "your password was set by an administrator; choose your own password first"}
	}
	return nil
}

// CodePasswordChange: the person must change the password an admin set
// before anything else (Error.Code).
const CodePasswordChange = "password_change_required"

// pending is a, allowed to do what a person who must change their
// password may: see who they are and change it.
func pending(a Actor) Actor {
	a.passwordChange = false
	return a
}

var (
	errReadOnly  = errorf(Forbidden, "this access token can only read; use one with write access to change anything")
	errAdminOnly = errorf(Forbidden, "only administrators can do this")
	errAllSites  = errorf(Forbidden, "only administrators of all sites can do this")
)

// needAdmin: changing what only admins change (people, sites, content
// types, settings).
func needAdmin(a Actor) error {
	if err := needAuth(a); err != nil {
		return err
	}
	if !a.isAdmin() {
		return errAdminOnly
	}
	if a.ReadOnly {
		return errReadOnly
	}
	return nil
}

// needAdminRead: reading what only admins see, also with a read-only
// access token.
func needAdminRead(a Actor) error {
	if err := needAuth(a); err != nil {
		return err
	}
	if !a.isAdmin() {
		return errAdminOnly
	}
	return nil
}

// needInstanceAdmin: changing the instance itself (creating and deleting
// sites, later people and settings): admins of all sites.
func needInstanceAdmin(a Actor) error {
	if err := needAdmin(a); err != nil {
		return err
	}
	if !a.AllSites {
		return errAllSites
	}
	return nil
}

// needInstanceRead: reading what concerns the whole instance (the activity
// log), also with a read-only access token: admins of all sites.
func needInstanceRead(a Actor) error {
	if err := needAdminRead(a); err != nil {
		return err
	}
	if !a.AllSites {
		return errAllSites
	}
	return nil
}

// needSession: what only a person who signed in with a password may do:
// managing access tokens and people, changing the password. A leaked token
// cannot make itself new ones.
func needSession(a Actor, what string) error {
	if err := needAuth(a); err != nil {
		return err
	}
	if a.Via != ViaSession {
		return errorf(Forbidden, "%s only works when signed in with a password, not with an access token", what)
	}
	return nil
}
