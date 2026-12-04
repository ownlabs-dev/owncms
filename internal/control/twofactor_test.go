package control

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

// twoFactorService is a service with Secrets (so two-factor sign-in can be
// set up), a clock the test moves, and the first admin.
func twoFactorService(t *testing.T, st *store.Store) (*Service, Actor, *time.Time) {
	t.Helper()
	box, err := panzerschrank.New(panzerschrank.GenerateKey())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	st.Now = clock
	ctx := context.Background()
	svc, err := New(ctx, Config{Store: st, Secrets: box, Now: clock})
	if err != nil {
		t.Fatal(err)
	}
	_, secret, err := svc.Setup(ctx, svc.SetupCode(), Credentials{Email: "ada@example.com", Password: testPassword, ClientIP: "192.0.2.1"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := svc.SessionActor(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	return svc, a, &now
}

// totp is the code an authenticator app shows for secret at t.
func totp(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(at.Unix()/30))
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[off:off+4])&0x7fffffff)%1_000_000)
}

func TestTwoFactor(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, a, now := twoFactorService(t, st)

		setup, err := svc.StartTwoFactor(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		if setup.Secret == "" || !strings.HasPrefix(setup.URI, "otpauth://totp/OwnCMS:") || len(setup.QR) == 0 {
			t.Fatalf("setup = %+v", setup)
		}
		_, err = svc.EnableTwoFactor(ctx, a, "000000")
		wantKind(t, err, Unauthenticated)
		codes, err := svc.EnableTwoFactor(ctx, a, totp(t, setup.Secret, *now))
		if err != nil || len(codes.Codes) != 10 {
			t.Fatalf("enable %v %v", codes, err)
		}
		*now = now.Add(time.Minute)
		if st, err := svc.TwoFactorStatus(ctx, a); err != nil || !st.Enabled || st.BackupCodesLeft != 10 {
			t.Fatalf("status %+v %v", st, err)
		}
		if me, _ := svc.Me(ctx, a); !me.TwoFactor {
			t.Fatal("Me without two_factor")
		}

		// Signing in now needs a code.
		c := Credentials{Email: "ada@example.com", Password: testPassword, ClientIP: "192.0.2.5"}
		_, _, err = svc.SignIn(ctx, c)
		var step *TwoFactorRequired
		if !errors.As(err, &step) || step.Pending == "" {
			t.Fatalf("sign-in without code: %v", err)
		}
		_, _, err = svc.SignInTwoFactor(ctx, step.Pending, "123456", c)
		wantKind(t, err, Unauthenticated)
		if CodeOf(err) != CodeInvalidCode {
			t.Fatalf("code %q", CodeOf(err))
		}
		u, secret, err := svc.SignInTwoFactor(ctx, step.Pending, totp(t, setup.Secret, *now), c)
		if err != nil || u.Email != "ada@example.com" || secret == "" {
			t.Fatalf("sign-in with code %+v %v", u, err)
		}
		// A backup code works once.
		_, _, err = svc.SignIn(ctx, c)
		errors.As(err, &step)
		if _, _, err := svc.SignInTwoFactor(ctx, step.Pending, codes.Codes[0], c); err != nil {
			t.Fatal(err)
		}
		_, _, err = svc.SignIn(ctx, c)
		errors.As(err, &step)
		_, _, err = svc.SignInTwoFactor(ctx, step.Pending, codes.Codes[0], c)
		wantKind(t, err, Unauthenticated)
		_, _, err = svc.SignInTwoFactor(ctx, "", "123456", c)
		if CodeOf(err) != CodeSignInExpired {
			t.Fatalf("no pending: %v", err)
		}

		// Tokens keep working without a code; they never manage it.
		tok, err := svc.CreateToken(ctx, a, "Claude", "write", 0)
		if err != nil {
			t.Fatal(err)
		}
		ta, err := svc.TokenActor(ctx, tok.Secret)
		if err != nil {
			t.Fatal(err)
		}
		_, err = svc.StartTwoFactor(ctx, ta)
		wantKind(t, err, Forbidden)
		wantKind(t, svc.DisableTwoFactor(ctx, ta, codes.Codes[1]), Forbidden)

		// New backup codes, then off with a code.
		*now = now.Add(time.Minute)
		fresh, err := svc.NewBackupCodes(ctx, a, totp(t, setup.Secret, *now))
		if err != nil || len(fresh.Codes) != 10 {
			t.Fatalf("new codes %v %v", fresh, err)
		}
		wantKind(t, svc.DisableTwoFactor(ctx, a, ""), Invalid)
		if err := svc.DisableTwoFactor(ctx, a, fresh.Codes[0]); err != nil {
			t.Fatal(err)
		}
		if _, _, err := svc.SignIn(ctx, c); err != nil {
			t.Fatalf("sign-in after turning off: %v", err)
		}
	})
}

func TestTwoFactorRecovery(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin, now := twoFactorService(t, st)
		if _, err := svc.AddPerson(ctx, admin, "eli@example.com", "given password 1", Access{Role: "editor", AllSites: true}); err != nil {
			t.Fatal(err)
		}
		eli := signIn(t, svc, "eli@example.com", "given password 1")
		if err := svc.ChangePassword(ctx, eli, "given password 1", "eli password 12"); err != nil {
			t.Fatal(err)
		}
		eli = signIn(t, svc, "eli@example.com", "eli password 12")
		setup, _ := svc.StartTwoFactor(ctx, eli)
		if _, err := svc.EnableTwoFactor(ctx, eli, totp(t, setup.Secret, *now)); err != nil {
			t.Fatal(err)
		}
		people, _ := svc.People(ctx, admin)
		var id string
		for _, p := range people {
			if p.Email == "eli@example.com" {
				id = p.ID
				if !p.TwoFactor {
					t.Fatal("people list without two_factor")
				}
			}
		}

		// Eli lost the phone: an admin sets a new password, which turns it off.
		if err := svc.SetPersonPassword(ctx, admin, id, "new given pass 1"); err != nil {
			t.Fatal(err)
		}
		if _, _, err := svc.SignIn(ctx, Credentials{Email: "eli@example.com", Password: "new given pass 1", ClientIP: "192.0.2.6"}); err != nil {
			t.Fatalf("sign-in after an admin set a password: %v", err)
		}

		// The command line turns it off for the admin.
		setup, _ = svc.StartTwoFactor(ctx, admin)
		if _, err := svc.EnableTwoFactor(ctx, admin, totp(t, setup.Secret, *now)); err != nil {
			t.Fatal(err)
		}
		if err := svc.ResetPassword(ctx, "ada@example.com", "reset password 123"); err != nil {
			t.Fatal(err)
		}
		if _, _, err := svc.SignIn(ctx, Credentials{Email: "ada@example.com", Password: "reset password 123", ClientIP: "192.0.2.7"}); err != nil {
			t.Fatalf("sign-in after reset: %v", err)
		}
	})
}
