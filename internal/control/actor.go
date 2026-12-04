package control

import (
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
// entries and media. An access token acts with exactly the rights of the
// person who made it, narrowed to reading with access "read": an AI
// program is not trusted less or more than its person, and every change it
// makes is recorded with its token's name.
type Actor struct {
	// UserID is the person's id; Name their e-mail address.
	UserID string
	Name   string
	Role   string
	// ReadOnly: an access token with access "read"; it may look but not
	// change anything.
	ReadOnly bool
	Via      string // "session" | "token" | "system"

	sessionID string // sesam's id of the session, to keep it on password change
	tokenName string // for the activity log
}

// System is OwnCMS itself, e.g. a background loop.
var System = Actor{Name: "system", Role: store.RoleAdmin, Via: ViaSystem}

func userActor(u store.User, via string) Actor {
	return Actor{UserID: u.ID, Name: u.Email, Role: u.Role, Via: via}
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
	return nil
}

var (
	errReadOnly  = errorf(Forbidden, "this access token can only read; use one with write access to change anything")
	errAdminOnly = errorf(Forbidden, "only administrators can do this")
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
