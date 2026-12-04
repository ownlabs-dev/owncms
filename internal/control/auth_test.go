package control

import (
	"context"
	"testing"

	"github.com/ownlabs-dev/depot/local"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

const testPassword = "correct horse battery"

func newService(t *testing.T, st *store.Store) *Service {
	t.Helper()
	media, err := local.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(context.Background(), Config{Store: st, Version: "test", Media: media, TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// setUp creates the first admin and returns the service and their actor.
func setUp(t *testing.T, st *store.Store) (*Service, Actor) {
	t.Helper()
	svc := newService(t, st)
	ctx := context.Background()
	_, secret, err := svc.Setup(ctx, svc.SetupCode(), Credentials{Email: "Ada@Example.com", Password: testPassword, ClientIP: "192.0.2.1"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := svc.SessionActor(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	return svc, a
}

func wantKind(t *testing.T, err error, k Kind) {
	t.Helper()
	if KindOf(err) != k {
		t.Fatalf("got %v (%v), want %v", err, KindOf(err), k)
	}
}

func TestSetupAndSignIn(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc := newService(t, st)
		if svc.SetupCode() == "" {
			t.Fatal("no setup code before the first admin")
		}
		if need, _ := svc.SetupRequired(ctx); !need {
			t.Fatal("setup not required")
		}
		_, _, err := svc.Setup(ctx, "WRONG", Credentials{Email: "ada@example.com", Password: testPassword, ClientIP: "192.0.2.1"})
		wantKind(t, err, Invalid)
		_, _, err = svc.Setup(ctx, svc.SetupCode(), Credentials{Email: "ada@example.com", Password: "short", ClientIP: "192.0.2.1"})
		wantKind(t, err, Invalid)

		u, secret, err := svc.Setup(ctx, svc.SetupCode(), Credentials{Email: "Ada@Example.com", Password: testPassword, ClientIP: "192.0.2.1"})
		if err != nil {
			t.Fatal(err)
		}
		if u.Email != "ada@example.com" || u.Role != store.RoleAdmin || secret == "" {
			t.Fatalf("setup: %+v", u)
		}
		if svc.SetupCode() != "" {
			t.Fatal("setup code left after setup")
		}
		_, _, err = svc.Setup(ctx, "ANY", Credentials{Email: "eve@example.com", Password: testPassword})
		wantKind(t, err, Conflict)

		a, err := svc.SessionActor(ctx, secret)
		if err != nil || a.Name != "ada@example.com" || a.Role != store.RoleAdmin || a.Via != ViaSession {
			t.Fatalf("session actor %+v %v", a, err)
		}

		_, _, err = svc.SignIn(ctx, Credentials{Email: "ada@example.com", Password: "wrong password", ClientIP: "192.0.2.2"})
		wantKind(t, err, Unauthenticated)
		_, secret2, err := svc.SignIn(ctx, Credentials{Email: " ADA@example.com", Password: testPassword, ClientIP: "192.0.2.2"})
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.SignOut(ctx, secret2); err != nil {
			t.Fatal(err)
		}
		_, err = svc.SessionActor(ctx, secret2)
		wantKind(t, err, Unauthenticated)

		// A new service on the same database needs no setup.
		if newService(t, st).SetupCode() != "" {
			t.Fatal("setup code after restart")
		}
	})
}

func TestSignInThrottled(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, _ := setUp(t, st)
		c := Credentials{Email: "ada@example.com", Password: "wrong password", ClientIP: "198.51.100.7"}
		for range loginMaxPerName {
			_, _, err := svc.SignIn(ctx, c)
			wantKind(t, err, Unauthenticated)
		}
		c.Password = testPassword
		_, _, err := svc.SignIn(ctx, c)
		wantKind(t, err, Throttled)
		// Another client still signs in.
		c.ClientIP = "198.51.100.8"
		if _, _, err := svc.SignIn(ctx, c); err != nil {
			t.Fatal(err)
		}
	})
}

func TestChangeAndResetPassword(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, a := setUp(t, st)
		wantKind(t, svc.ChangePassword(ctx, a, "wrong current", "a new password here"), Invalid)
		if err := svc.ChangePassword(ctx, a, testPassword, "a new password here"); err != nil {
			t.Fatal(err)
		}
		// The session that changed it stays.
		if _, err := svc.Me(ctx, a); err != nil {
			t.Fatal(err)
		}
		if _, _, err := svc.SignIn(ctx, Credentials{Email: "ada@example.com", Password: "a new password here", ClientIP: "192.0.2.3"}); err != nil {
			t.Fatal(err)
		}
		wantKind(t, svc.ResetPassword(ctx, "nobody@example.com", "another password"), NotFound)
		if err := svc.ResetPassword(ctx, "ada@example.com", "reset password 123"); err != nil {
			t.Fatal(err)
		}
		if _, _, err := svc.SignIn(ctx, Credentials{Email: "ada@example.com", Password: "reset password 123", ClientIP: "192.0.2.3"}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestTokens(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, a := setUp(t, st)

		_, err := svc.CreateToken(ctx, a, "", "write", 0)
		wantKind(t, err, Invalid)
		_, err = svc.CreateToken(ctx, a, "Claude", "admin", 0)
		wantKind(t, err, Invalid)

		w, err := svc.CreateToken(ctx, a, "Claude", "write", 0)
		if err != nil {
			t.Fatal(err)
		}
		r, err := svc.CreateToken(ctx, a, "Reader", "read", 30)
		if err != nil {
			t.Fatal(err)
		}
		if w.Secret[:len(TokenPrefix)] != TokenPrefix || r.ExpiresAt == nil {
			t.Fatalf("tokens %+v %+v", w, r)
		}

		ta, err := svc.TokenActor(ctx, w.Secret)
		if err != nil || ta.Via != ViaToken || ta.ReadOnly || ta.Role != store.RoleAdmin || ta.label() != "ada@example.com via token Claude" {
			t.Fatalf("token actor %+v %v", ta, err)
		}
		ra, err := svc.TokenActor(ctx, r.Secret)
		if err != nil || !ra.ReadOnly {
			t.Fatalf("read token %+v %v", ra, err)
		}
		// A token reads the activity log like its person, but never manages
		// tokens or the password.
		if _, err := svc.Activities(ctx, ra, 10); err != nil {
			t.Fatal(err)
		}
		_, err = svc.CreateToken(ctx, ta, "More", "write", 0)
		wantKind(t, err, Forbidden)
		wantKind(t, svc.ChangePassword(ctx, ta, testPassword, "a new password here"), Forbidden)

		_, err = svc.TokenActor(ctx, "ocm_nonsense")
		wantKind(t, err, Unauthenticated)
		_, err = svc.TokenActor(ctx, "Bearer x")
		wantKind(t, err, Unauthenticated)

		if err := svc.DeleteToken(ctx, a, w.ID); err != nil {
			t.Fatal(err)
		}
		_, err = svc.TokenActor(ctx, w.Secret)
		wantKind(t, err, Unauthenticated)
		list, err := svc.Tokens(ctx, a)
		if err != nil || len(list) != 1 || list[0].Name != "Reader" {
			t.Fatalf("tokens %+v %v", list, err)
		}

		acts, err := svc.Activities(ctx, a, 10)
		if err != nil || len(acts) != 4 || acts[0].Action != "token.delete" || acts[3].Action != "setup" {
			t.Fatalf("activity %+v %v", acts, err)
		}
	})
}

func TestZeroActorMayDoNothing(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, _ := setUp(t, st)
		var nobody Actor
		_, err := svc.Me(ctx, nobody)
		wantKind(t, err, Unauthenticated)
		_, err = svc.Activities(ctx, nobody, 1)
		wantKind(t, err, Unauthenticated)
		_, err = svc.Tokens(ctx, nobody)
		wantKind(t, err, Unauthenticated)
	})
}
