package control

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ownlabs-dev/panzerschrank"
	"github.com/ownlabs-dev/sesam/v2/plugins/twofactor"

	"github.com/ownlabs-dev/owncms/internal/qrcode"
	"github.com/ownlabs-dev/owncms/internal/store"
)

// Two-factor sign-in is sesam's twofactor plugin, as in OwnMail: after the
// password, a code from an authenticator app or one of ten backup codes.
// The app secrets are sealed with secret.key (Config.Secrets) under the
// plugin's own purpose ("twofactor:" + sesam user id); backup codes are
// stored as hashes. Both live in sesam's auth_twofactor_* tables.
//
// Signing in with a password then stops before a session exists: SignIn
// returns a *TwoFactorRequired whose Pending token the front door keeps in
// a short-lived cookie, and SignInTwoFactor finishes the sign-in with a
// code. Access tokens never go through sesam's sign-in, so they keep
// working without a code. Setting it up, turning it off and new backup
// codes need a password session (needSession).
//
// Recovery: owncms admin reset-password, and an admin of all sites setting
// a new password (SetPersonPassword), turn it off.

// twoFactorIssuer is the name authenticator apps show next to the account.
const twoFactorIssuer = "OwnCMS"

// Error codes of two-factor sign-in (Error.Code).
const (
	CodeTwoFactorRequired = "two_factor_required"
	CodeInvalidCode       = "invalid_code"
	CodeSignInExpired     = "sign_in_expired"
)

// TwoFactorRequired is returned by SignIn when the person has two-factor
// sign-in on: the password was right, the code is still missing. Pending
// identifies the waiting sign-in for SignInTwoFactor; it works for TTL.
type TwoFactorRequired struct {
	Pending string
	TTL     time.Duration
}

func (e *TwoFactorRequired) Error() string {
	return "enter the code from your authenticator app or one of your backup codes"
}

// TwoFactorStatus tells whether two-factor sign-in is on for the actor.
type TwoFactorStatus struct {
	Enabled bool `json:"enabled"`
	// BackupCodesLeft is how many backup codes are still unused.
	BackupCodesLeft int64 `json:"backup_codes_left"`
}

// TwoFactorSetup is what the person adds to an authenticator app. QR is
// the otpauth URI as a QR code: one string per row, "1" for a dark module.
type TwoFactorSetup struct {
	Secret string   `json:"secret"`
	URI    string   `json:"uri"`
	QR     []string `json:"qr"`
}

// BackupCodes are new backup codes, shown once.
type BackupCodes struct {
	Codes []string `json:"backup_codes"`
}

// newTwoFactor returns the plugin. Without Secrets (the command line,
// which only resets) it gets a throwaway key: Reset needs none, and
// setting up is refused (twoFactorSetupOff), as a secret sealed with it
// could never be read again.
func (s *Service) newTwoFactor() (*twofactor.Plugin, error) {
	box := s.secrets
	if box == nil {
		var err error
		if box, err = panzerschrank.New(panzerschrank.GenerateKey()); err != nil {
			return nil, err
		}
		s.twoFactorSetupOff = true
	}
	return twofactor.New(twofactor.Options{Box: box, Issuer: twoFactorIssuer}), nil
}

// twoFactorError turns an error of the twofactor plugin into one of
// OwnCMS, with OwnCMS's wording.
func twoFactorError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, twofactor.ErrInvalidCode):
		return &Error{Kind: Unauthenticated, Msg: "the code is wrong or was already used", Code: CodeInvalidCode}
	case errors.Is(err, twofactor.ErrSignInExpired):
		return &Error{Kind: Unauthenticated, Msg: "this sign-in took too long; please sign in again", Code: CodeSignInExpired}
	case errors.Is(err, twofactor.ErrNotEnabled):
		return errorf(Conflict, "two-factor sign-in is not turned on")
	case errors.Is(err, twofactor.ErrAlreadyEnabled):
		return errorf(Conflict, "two-factor sign-in is already turned on")
	case errors.Is(err, twofactor.ErrNotSetUp):
		return errorf(Conflict, "start setting up two-factor sign-in first")
	case errors.Is(err, twofactor.ErrUnavailable):
		// The cause (usually another secret.key than before) is logged by
		// sesam.
		return errorf(Unavailable, "two-factor sign-in cannot be checked right now; the reason is in the server's log")
	}
	return authError(err)
}

// SignInTwoFactor finishes a sign-in that stopped with *TwoFactorRequired:
// pending is its token, code a code from the app or a backup code. Wrong
// codes are limited per person (sesam's twofactor plugin).
func (s *Service) SignInTwoFactor(ctx context.Context, pending, code string, c Credentials) (User, string, error) {
	if err := needCode(code); err != nil {
		return User{}, "", err
	}
	if pending == "" {
		return User{}, "", twoFactorError(twofactor.ErrSignInExpired)
	}
	au, secret, _, err := s.tf.VerifySignIn(ctx, pending, code, c.meta())
	if err != nil {
		return User{}, "", twoFactorError(err)
	}
	return s.finishSignIn(ctx, au.ID, secret)
}

// actorUser returns the user of a session actor.
func (s *Service) actorUser(ctx context.Context, a Actor) (store.User, error) {
	u, err := s.store.User(ctx, a.UserID)
	if err != nil {
		return store.User{}, storeError(err)
	}
	return u, nil
}

// TwoFactorStatus tells whether the actor has two-factor sign-in on and
// how many backup codes are left.
func (s *Service) TwoFactorStatus(ctx context.Context, a Actor) (TwoFactorStatus, error) {
	if err := needSession(a, "two-factor sign-in"); err != nil {
		return TwoFactorStatus{}, err
	}
	u, err := s.actorUser(ctx, a)
	if err != nil {
		return TwoFactorStatus{}, err
	}
	st, err := s.tf.Status(ctx, u.AuthUserID)
	if err != nil {
		return TwoFactorStatus{}, twoFactorError(err)
	}
	return TwoFactorStatus{Enabled: st.Enabled, BackupCodesLeft: st.BackupCodesLeft}, nil
}

// StartTwoFactor creates a new secret for the actor's authenticator app.
// Two-factor sign-in is on only after EnableTwoFactor with a code. Calling
// it again replaces a secret that was not confirmed.
func (s *Service) StartTwoFactor(ctx context.Context, a Actor) (TwoFactorSetup, error) {
	if err := needSession(a, "setting up two-factor sign-in"); err != nil {
		return TwoFactorSetup{}, err
	}
	if s.twoFactorSetupOff {
		return TwoFactorSetup{}, errorf(Unavailable, "two-factor sign-in cannot be set up here")
	}
	u, err := s.actorUser(ctx, a)
	if err != nil {
		return TwoFactorSetup{}, err
	}
	au, err := s.auth.User(ctx, u.AuthUserID)
	if err != nil {
		return TwoFactorSetup{}, newError(Internal, err)
	}
	info, err := s.tf.Setup(ctx, au)
	if err != nil {
		return TwoFactorSetup{}, twoFactorError(err)
	}
	rows, err := qrcode.Rows(info.URI)
	if err != nil {
		return TwoFactorSetup{}, newError(Internal, err)
	}
	return TwoFactorSetup{Secret: info.Secret, URI: info.URI, QR: rows}, nil
}

// EnableTwoFactor turns two-factor sign-in on with a code from the app and
// returns the backup codes. They are shown only here.
func (s *Service) EnableTwoFactor(ctx context.Context, a Actor, code string) (BackupCodes, error) {
	if err := needSession(a, "turning on two-factor sign-in"); err != nil {
		return BackupCodes{}, err
	}
	if err := needCode(code); err != nil {
		return BackupCodes{}, err
	}
	u, err := s.actorUser(ctx, a)
	if err != nil {
		return BackupCodes{}, err
	}
	codes, err := s.tf.Enable(ctx, u.AuthUserID, code)
	if err != nil {
		return BackupCodes{}, twoFactorError(err)
	}
	s.record(ctx, a, "user.two-factor-on", u.Email, "")
	return BackupCodes{Codes: codes}, nil
}

// DisableTwoFactor turns two-factor sign-in off. It needs a code from the
// app or a backup code, so a session left open is not enough.
func (s *Service) DisableTwoFactor(ctx context.Context, a Actor, code string) error {
	if err := needSession(a, "turning off two-factor sign-in"); err != nil {
		return err
	}
	if err := needCode(code); err != nil {
		return err
	}
	u, err := s.actorUser(ctx, a)
	if err != nil {
		return err
	}
	if err := s.tf.Disable(ctx, u.AuthUserID, code); err != nil {
		return twoFactorError(err)
	}
	s.record(ctx, a, "user.two-factor-off", u.Email, "")
	return nil
}

// NewBackupCodes replaces the actor's backup codes after checking a code.
func (s *Service) NewBackupCodes(ctx context.Context, a Actor, code string) (BackupCodes, error) {
	if err := needSession(a, "making new backup codes"); err != nil {
		return BackupCodes{}, err
	}
	if err := needCode(code); err != nil {
		return BackupCodes{}, err
	}
	u, err := s.actorUser(ctx, a)
	if err != nil {
		return BackupCodes{}, err
	}
	codes, err := s.tf.RegenerateBackupCodes(ctx, u.AuthUserID, code)
	if err != nil {
		return BackupCodes{}, twoFactorError(err)
	}
	s.record(ctx, a, "user.backup-codes", u.Email, "")
	return BackupCodes{Codes: codes}, nil
}

// twoFactorOn tells whether a sign-in user has two-factor sign-in on.
func (s *Service) twoFactorOn(ctx context.Context, authUserID string) (bool, error) {
	if authUserID == "" {
		return false, nil
	}
	on, err := s.tf.Enabled(ctx, authUserID)
	if err != nil {
		return false, newError(Internal, err)
	}
	return on, nil
}

// turnOffTwoFactor turns a sign-in user's two-factor sign-in off without a
// code (recovery); it reports whether it was on.
func (s *Service) turnOffTwoFactor(ctx context.Context, authUserID string) (bool, error) {
	on, err := s.twoFactorOn(ctx, authUserID)
	if err != nil || !on {
		return false, err
	}
	if err := s.tf.Reset(ctx, authUserID); err != nil {
		return false, newError(Internal, err)
	}
	return true, nil
}

func needCode(code string) error {
	if strings.TrimSpace(code) == "" {
		return errorf(Invalid, "enter a code from your authenticator app or one of your backup codes")
	}
	return nil
}
