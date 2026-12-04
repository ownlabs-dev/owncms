package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/ownlabs-dev/sesam/v2"
	"github.com/ownlabs-dev/sesam/v2/plugins/password"
)

// Signing in is done by sesam (github.com/ownlabs-dev/sesam): its users,
// password hashes, sessions and attempt counters live in the auth_* tables
// next to OwnCMS's own data, in the same ablage store. A user (users: id,
// e-mail address, role) points at their sesam user with auth_user_id;
// everything else (access tokens, the activity log) uses the user's id.
// OwnCMS calls sesam's Go API from its own handlers and keeps its own
// cookie, CSRF header and same-origin check (internal/api): sesam's HTTP
// handler is not mounted.
//
// Two-factor sign-in is sesam's twofactor plugin (twofactor.go): signIn
// turns its *StepRequiredError into a *TwoFactorRequired. OAuth for AI
// programs (its oauthserver plugin) is added to the plugins here when it
// comes.

// noClientLimit puts sesam's own per-client limit out of reach: it would
// refuse a correct password too, which OwnCMS's per-client limit must
// never do (see loginMaxPerClient); OwnCMS counts per client itself.
const noClientLimit = 1 << 30

// Password length in characters.
const (
	minPasswordLen = 10
	maxPasswordLen = 200
)

// errWrongCredentials is the answer to a wrong address or password.
var errWrongCredentials = errorf(Unauthenticated, "the e-mail address or the password is wrong")

func (c Credentials) meta() sesam.SessionMeta {
	return sesam.SessionMeta{IP: c.ClientIP, UserAgent: c.UserAgent}
}

// initSignIn sets up sesam on the store and makes the setup code while
// nobody can sign in yet.
func (s *Service) initSignIn(ctx context.Context) error {
	s.signin.checks = make(chan struct{}, maxPasswordChecks)
	s.pw = password.New(password.Options{
		Identifier:           password.Email,
		DisableSignUp:        true,
		MinLength:            minPasswordLen,
		MaxLength:            maxPasswordLen,
		MaxAttemptsPerName:   loginMaxPerAddress,
		MaxAttemptsPerClient: noClientLimit,
		AttemptWindow:        loginWindow,
	})
	var err error
	if s.tf, err = s.newTwoFactor(); err != nil {
		return err
	}
	s.auth, err = sesam.New(sesam.Config{
		Store: s.store.Ablage(),
		// BaseURL, the cookie and the request header only matter for
		// sesam's own HTTP handler, which OwnCMS does not use.
		BaseURL: "http://localhost",
		Session: sesam.SessionConfig{IdleTimeout: SessionIdleTimeout, MaxLifetime: SessionLifetime},
		Now:     func() time.Time { return s.now() },
		Plugins: []sesam.Plugin{s.pw, s.tf},
	})
	if err != nil {
		return err
	}
	// The store migrated sesam's tables with its own already; this adds
	// what the plugins declared, if anything.
	if err := s.auth.Migrate(ctx); err != nil {
		return fmt.Errorf("sign-in tables: %w", err)
	}
	n, err := s.store.CountUsers(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		s.signin.setupCode = newSetupCode()
	}
	return nil
}

// signIn checks the credentials with sesam's password plugin, within
// OwnCMS's attempt limits, and starts a session.
func (s *Service) signIn(ctx context.Context, c Credentials) (sesam.User, string, error) {
	email := normalizeEmail(c.Email)
	client := clientKey(c.ClientIP)
	pairKey, clientLimitKey := "owncms:sign-in:pair:"+email+"|"+client, "owncms:sign-in:client:"+client
	if err := s.auth.Limit(ctx, pairKey, loginMaxPerName, loginWindow); err != nil {
		return sesam.User{}, "", authError(err)
	}
	clientLimited := false
	if err := s.auth.Limit(ctx, clientLimitKey, loginMaxPerClient, loginWindow); errors.Is(err, sesam.ErrRateLimited) {
		clientLimited = true
	} else if err != nil {
		return sesam.User{}, "", newError(Internal, err)
	}
	if c.Password == "" {
		// Counted like a wrong password, without hashing anything.
		if clientLimited {
			return sesam.User{}, "", errThrottled
		}
		return sesam.User{}, "", errWrongCredentials
	}
	au, secret, _, err := s.pw.SignIn(ctx, password.Credentials{Identifier: email, Password: c.Password}, c.meta())
	if errors.Is(err, sesam.ErrInvalidCredentials) {
		if clientLimited {
			return sesam.User{}, "", errThrottled
		}
		return sesam.User{}, "", errWrongCredentials
	}
	// The password was right also when a code is still needed.
	var step *sesam.StepRequiredError
	if errors.As(err, &step) {
		err = &TwoFactorRequired{Pending: step.Token, TTL: step.TTL}
	} else if err != nil {
		return sesam.User{}, "", authError(err)
	}
	// Only this client's count for the address starts over (sesam starts
	// the one of the address over); a correct password is no failure of
	// the client.
	if err := s.auth.ResetLimit(ctx, pairKey); err != nil {
		slog.Warn("could not reset sign-in attempts", "err", err)
	}
	if err := s.auth.UndoLimit(ctx, clientLimitKey); err != nil {
		slog.Warn("could not reset sign-in attempts", "err", err)
	}
	return au, secret, err
}

// dropAuthUser removes a sesam user whose user could not be created or was
// removed.
func (s *Service) dropAuthUser(ctx context.Context, id string) {
	if err := s.auth.DeleteUser(ctx, id); err != nil && !errors.Is(err, sesam.ErrNotFound) {
		slog.Warn("could not remove an unused sign-in user", "err", err)
	}
}

// authError turns an error of sesam into one of OwnCMS, with OwnCMS's
// wording.
func authError(err error) error {
	var rl *sesam.RateLimitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &rl):
		return errThrottled
	case errors.Is(err, sesam.ErrEmailTaken):
		return errorf(Conflict, "there is a user with this address already")
	case errors.Is(err, sesam.ErrWrongPassword):
		return errorf(Invalid, "the current password is wrong")
	case errors.Is(err, sesam.ErrInvalidCredentials):
		return errWrongCredentials
	case errors.Is(err, sesam.ErrInvalidInput):
		return errorf(Invalid, "%s", lowerFirst(strings.TrimSuffix(err.Error(), ".")))
	}
	return newError(Internal, err)
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
