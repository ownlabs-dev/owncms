package control

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/mail"
	"net/netip"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ownlabs-dev/sesam/v2"

	"github.com/ownlabs-dev/owncms/internal/store"
)

// People sign in with their e-mail address and password and get a session
// cookie. Users, password hashes (argon2id), sessions and attempt counters
// are sesam's (signin.go). The very first admin is created in the first-run
// setup, which needs the one-time setup code printed to the log at start,
// so an exposed fresh instance cannot be taken over by whoever finds it
// first.

// A session ends after SessionIdleTimeout without use, and in any case
// SessionLifetime after it started.
const (
	SessionIdleTimeout = 3 * 24 * time.Hour
	SessionLifetime    = 30 * 24 * time.Hour
	// sessionCleanupEvery is how often ended sessions and old attempt
	// counters are removed.
	sessionCleanupEvery = time.Hour
)

// Sign-in throttling, counted in failed attempts within loginWindow:
//
//   - per address and client (loginMaxPerName): the client that guesses a
//     password is stopped, also for the right password, without locking
//     the person out everywhere else;
//   - per address over all clients (loginMaxPerAddress): bounds guessing
//     spread over many clients;
//   - per client over all addresses (loginMaxPerClient): once exceeded,
//     every wrong attempt from the client is answered "too many attempts",
//     but a correct password still signs in. Many people may share one
//     client address (an office, a reverse proxy without -trusted-proxies),
//     so this limit alone must never shut out someone who knows their
//     password.
//
// The counters are sesam's (auth_rate_limits), so they survive a restart.
// The setup code counts per client, ChangePassword per user.
const (
	loginWindow        = 15 * time.Minute
	loginMaxPerName    = 5
	loginMaxPerAddress = 50
	loginMaxPerClient  = 20
	// maxPasswordChecks bounds the sign-ins and password changes in flight;
	// beyond it requests are turned away instead of queueing for the
	// memory-hungry password hashing.
	maxPasswordChecks = 8
)

// signin is the state of signing in that lives in memory only.
type signin struct {
	mu sync.Mutex
	// setupCode is the one-time code of the first-run setup; "" once
	// someone can sign in.
	setupCode string
	checks    chan struct{}
}

// User is what callers see of a person who signs in; never the password
// hash.
type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	// AllSites: the person works on every site; otherwise only on Sites
	// (their ids).
	AllSites bool     `json:"all_sites"`
	Sites    []string `json:"sites"`
	// PasswordChange: the password was set by an admin and has to be
	// changed before anything else.
	PasswordChange bool `json:"password_change"`
	// TwoFactor: the person signs in with a code after the password.
	TwoFactor bool `json:"two_factor"`
}

// userView is u as callers see it, without its sites (see userViews).
func userView(u store.User) User {
	return User{ID: u.ID, Email: u.Email, Role: u.Role, CreatedAt: u.CreatedAt, AllSites: !u.SitesOnly, Sites: []string{},
		PasswordChange: u.PasswordChange}
}

// userViews are the users with their sites.
func (s *Service) userViews(ctx context.Context, list ...store.User) ([]User, error) {
	var ids []string
	for _, u := range list {
		if u.SitesOnly {
			ids = append(ids, u.ID)
		}
	}
	sites, err := s.store.UserSites(ctx, ids...)
	if err != nil {
		return nil, storeError(err)
	}
	out := make([]User, len(list))
	for i, u := range list {
		out[i] = userView(u)
		if v := sites[u.ID]; v != nil {
			out[i].Sites = v
		}
		if out[i].TwoFactor, err = s.twoFactorOn(ctx, u.AuthUserID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Credentials are a sign-in attempt. ClientIP keys the attempt limits;
// UserAgent is kept with the session.
type Credentials struct {
	Email     string
	Password  string
	ClientIP  string
	UserAgent string
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	// crypto/rand.Read never fails on supported platforms.
	rand.Read(b)
	return b
}

func randomString(n int) string { return base64.RawURLEncoding.EncodeToString(randomBytes(n)) }

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// setupAlphabet leaves out letters and digits that are easily confused.
const setupAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func newSetupCode() string {
	var b strings.Builder
	// 32 symbols: each random byte maps without bias via its low 5 bits.
	for i, r := range randomBytes(24) {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		b.WriteByte(setupAlphabet[r&31])
	}
	return b.String()
}

// clientKey is the unit attempts are counted in per client: the address
// for IPv4, the /48 for IPv6 (one customer often gets a whole /48).
func clientKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	a = a.Unmap()
	if !a.Is6() {
		return a.String()
	}
	p, err := a.WithZone("").Prefix(48)
	if err != nil {
		return ip
	}
	return p.String()
}

func normalizeEmail(v string) string { return store.NormalizeEmail(v) }

func validEmail(v string) (string, error) {
	e := normalizeEmail(v)
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || a.Name != "" || len(e) > 254 || !strings.Contains(e[strings.LastIndex(e, "@")+1:], ".") {
		return "", errorf(Invalid, "%q is not a valid e-mail address", strings.TrimSpace(v))
	}
	return e, nil
}

func validatePassword(pw string) error {
	if n := utf8.RuneCountInString(pw); n < minPasswordLen || n > maxPasswordLen {
		return errorf(Invalid, "the password must be between %d and %d characters long", minPasswordLen, maxPasswordLen)
	}
	return nil
}

var errThrottled = errorf(Throttled, "too many failed attempts; wait a few minutes and try again")

// passwordCheck takes a slot for hashing; false means too many are running.
func (s *Service) passwordCheck() (release func(), ok bool) {
	select {
	case s.signin.checks <- struct{}{}:
		return func() { <-s.signin.checks }, true
	default:
		return nil, false
	}
}

// SetupCode returns the one-time code of the first-run setup, "" when
// OwnCMS is set up. cmd/owncms prints it to the log at start.
func (s *Service) SetupCode() string {
	s.signin.mu.Lock()
	defer s.signin.mu.Unlock()
	return s.signin.setupCode
}

// SetupRequired reports whether nobody can sign in yet.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	n, err := s.store.CountUsers(ctx)
	if err != nil {
		return false, storeError(err)
	}
	return n == 0, nil
}

// Setup creates the first admin with the one-time setup code and signs
// them in. Once someone can sign in it always answers Conflict.
func (s *Service) Setup(ctx context.Context, code string, c Credentials) (User, string, error) {
	alreadySetUp := errorf(Conflict, "OwnCMS is set up already; sign in instead")
	if needed, err := s.SetupRequired(ctx); err != nil {
		return User{}, "", err
	} else if !needed {
		return User{}, "", alreadySetUp
	}
	key := "owncms:setup:" + clientKey(c.ClientIP)
	if err := s.auth.Limit(ctx, key, loginMaxPerName, loginWindow); err != nil {
		return User{}, "", authError(err)
	}
	want := s.SetupCode()
	got := strings.ToUpper(strings.TrimSpace(code))
	if want == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return User{}, "", errorf(Invalid, "the setup code is wrong; it is in the server's log")
	}
	email, err := validEmail(c.Email)
	if err != nil {
		return User{}, "", err
	}
	if err := validatePassword(c.Password); err != nil {
		return User{}, "", err
	}
	release, ok := s.passwordCheck()
	if !ok {
		return User{}, "", errThrottled
	}
	au, err := s.pw.CreateUser(ctx, sesam.NewUser{Email: email}, c.Password)
	release()
	if errors.Is(err, sesam.ErrEmailTaken) {
		return User{}, "", alreadySetUp
	}
	if err != nil {
		return User{}, "", authError(err)
	}
	u, err := s.store.CreateUser(ctx, email, au.ID, store.RoleAdmin, nil, true)
	if err != nil {
		s.dropAuthUser(ctx, au.ID)
		if errors.Is(err, store.ErrConflict) {
			return User{}, "", alreadySetUp
		}
		return User{}, "", storeError(err)
	}
	if err := s.auth.ResetLimit(ctx, key); err != nil {
		slog.Warn("could not reset the attempts of the setup code", "err", err)
	}
	s.signin.mu.Lock()
	s.signin.setupCode = ""
	s.signin.mu.Unlock()
	secret, _, err := s.auth.SignIn(ctx, au, c.meta())
	if err != nil {
		return User{}, "", authError(err)
	}
	s.record(ctx, Actor{Name: u.Email}, "setup", u.Email, "first admin created")
	return userView(u), secret, nil
}

// SignIn checks a person's address and password and starts a session.
func (s *Service) SignIn(ctx context.Context, c Credentials) (User, string, error) {
	release, ok := s.passwordCheck()
	if !ok {
		return User{}, "", errThrottled
	}
	defer release()
	au, secret, err := s.signIn(ctx, c)
	if err != nil {
		return User{}, "", err
	}
	return s.finishSignIn(ctx, au.ID, secret)
}

// finishSignIn looks up the user of a new session.
func (s *Service) finishSignIn(ctx context.Context, authUserID, secret string) (User, string, error) {
	u, err := s.store.UserByAuthUserID(ctx, authUserID)
	if err != nil {
		// A sesam user without a user of OwnCMS signs in nowhere.
		s.endSession(ctx, secret)
		if errors.Is(err, store.ErrNotFound) {
			return User{}, "", errWrongCredentials
		}
		return User{}, "", storeError(err)
	}
	v, err := s.userViews(ctx, u)
	if err != nil {
		s.endSession(ctx, secret)
		return User{}, "", err
	}
	return v[0], secret, nil
}

// SessionActor returns the actor of a session cookie value. Using a
// session keeps it alive, up to its full lifetime.
func (s *Service) SessionActor(ctx context.Context, secret string) (Actor, error) {
	ended := errorf(Unauthenticated, "your session has ended; please sign in again")
	sess, au, err := s.auth.Session(ctx, secret)
	if errors.Is(err, sesam.ErrUnauthenticated) {
		return Actor{}, ended
	}
	if err != nil {
		return Actor{}, newError(Internal, err)
	}
	u, err := s.store.UserByAuthUserID(ctx, au.ID)
	if errors.Is(err, store.ErrNotFound) {
		return Actor{}, ended
	}
	if err != nil {
		return Actor{}, storeError(err)
	}
	a, err := s.userActor(ctx, u, ViaSession)
	if err != nil {
		return Actor{}, err
	}
	a.sessionID = sess.ID
	a.passwordChange = u.PasswordChange
	return a, nil
}

// Me returns the signed-in person.
func (s *Service) Me(ctx context.Context, a Actor) (User, error) {
	if err := needAuth(pending(a)); err != nil {
		return User{}, err
	}
	u, err := s.store.User(ctx, a.UserID)
	if err != nil {
		return User{}, storeError(err)
	}
	v, err := s.userViews(ctx, u)
	if err != nil {
		return User{}, err
	}
	return v[0], nil
}

// SignOut ends the session with the cookie value secret.
func (s *Service) SignOut(ctx context.Context, secret string) error {
	if err := s.auth.SignOut(ctx, secret); err != nil {
		return newError(Internal, err)
	}
	return nil
}

// endSession ends a session that was started but must not be used.
func (s *Service) endSession(ctx context.Context, secret string) {
	if err := s.auth.SignOut(ctx, secret); err != nil {
		slog.Warn("could not end a session", "err", err)
	}
}

// ChangePassword replaces the signed-in person's password; their other
// sessions end.
func (s *Service) ChangePassword(ctx context.Context, a Actor, current, next string) error {
	if err := needSession(pending(a), "changing the password"); err != nil {
		return err
	}
	u, err := s.store.User(ctx, a.UserID)
	if err != nil {
		return storeError(err)
	}
	key := "owncms:change:" + u.ID
	if err := s.auth.Limit(ctx, key, loginMaxPerName, loginWindow); err != nil {
		return authError(err)
	}
	if err := validatePassword(next); err != nil {
		return err
	}
	release, ok := s.passwordCheck()
	if !ok {
		return errThrottled
	}
	err = s.pw.ChangePassword(ctx, u.AuthUserID, current, next, a.sessionID)
	release()
	if err != nil {
		return authError(err)
	}
	if err := s.auth.ResetLimit(ctx, key); err != nil {
		slog.Warn("could not reset the attempts of a password change", "err", err)
	}
	if err := s.store.SetPasswordAt(ctx, u.ID); err != nil {
		return storeError(err)
	}
	if u.PasswordChange {
		if err := s.store.SetPasswordChange(ctx, u.ID, false); err != nil {
			return storeError(err)
		}
	}
	s.record(ctx, a, "user.password", u.Email, "")
	return nil
}

// ResetPassword sets a new password for the person with the address, turns
// their two-factor sign-in off and ends all their sessions: local recovery
// on the server's command line (owncms admin reset-password), never
// reachable over the network. Whoever lost their password may well have
// lost their phone too.
func (s *Service) ResetPassword(ctx context.Context, email, password string) error {
	u, err := s.store.UserByEmail(ctx, email)
	if err != nil {
		return storeError(err)
	}
	if err := validatePassword(password); err != nil {
		return err
	}
	off, err := s.turnOffTwoFactor(ctx, u.AuthUserID)
	if err != nil {
		return err
	}
	if err := s.pw.SetPassword(ctx, u.AuthUserID, password); err != nil {
		return authError(err)
	}
	if err := s.store.SetPasswordAt(ctx, u.ID); err != nil {
		return storeError(err)
	}
	detail := "on the command line"
	if off {
		detail += "; two-factor sign-in turned off"
	}
	s.record(ctx, System, "user.password-reset", u.Email, detail)
	return nil
}

// NewPassword makes a random password that meets the rules, for the
// command line reset.
func NewPassword() string { return randomString(18) }

// runSessionCleanup removes ended sessions and old attempt counters now
// and then.
func (s *Service) runSessionCleanup(ctx context.Context) {
	for {
		if err := s.auth.DeleteExpired(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("could not remove ended sessions", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(sessionCleanupEvery):
		}
	}
}
