package control

import (
	"context"
	"testing"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

// signIn signs a person in and returns their session actor.
func signIn(t *testing.T, svc *Service, email, password string) Actor {
	t.Helper()
	ctx := context.Background()
	_, secret, err := svc.SignIn(ctx, Credentials{Email: email, Password: password, ClientIP: "203.0.113.9"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := svc.SessionActor(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAddPersonMustChangePassword(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blog, _ := svc.CreateSite(ctx, admin, NewSite{Name: "Blog"})

		_, err := svc.AddPerson(ctx, admin, "eli@example.com", "given password 1", Access{Role: "author", AllSites: true})
		wantKind(t, err, Invalid)
		_, err = svc.AddPerson(ctx, admin, "eli@example.com", "given password 1", Access{Role: "editor"})
		wantKind(t, err, Invalid) // neither all sites nor any site
		_, err = svc.AddPerson(ctx, admin, "eli@example.com", "given password 1", Access{Role: "editor", Sites: []string{"nope"}})
		wantKind(t, err, Invalid)

		u, err := svc.AddPerson(ctx, admin, "Eli@Example.com", "given password 1", Access{Role: "editor", Sites: []string{"blog"}})
		if err != nil {
			t.Fatal(err)
		}
		if u.Email != "eli@example.com" || u.Role != "editor" || u.AllSites || len(u.Sites) != 1 || u.Sites[0] != blog.ID || !u.PasswordChange {
			t.Fatalf("added %+v", u)
		}
		_, err = svc.AddPerson(ctx, admin, "eli@example.com", "given password 1", Access{Role: "editor", AllSites: true})
		wantKind(t, err, Conflict)

		// Until they choose their own password, they can only see who they
		// are and change it.
		eli := signIn(t, svc, "eli@example.com", "given password 1")
		_, err = svc.Sites(ctx, eli)
		wantKind(t, err, Forbidden)
		if CodeOf(err) != CodePasswordChange {
			t.Fatalf("code %q", CodeOf(err))
		}
		if me, err := svc.Me(ctx, eli); err != nil || !me.PasswordChange {
			t.Fatalf("me %+v %v", me, err)
		}
		if err := svc.ChangePassword(ctx, eli, "given password 1", "my own password 1"); err != nil {
			t.Fatal(err)
		}
		eli = signIn(t, svc, "eli@example.com", "my own password 1")
		list, err := svc.Sites(ctx, eli)
		if err != nil || len(list) != 1 {
			t.Fatalf("sites %v %v", list, err)
		}
	})
}

func TestManagePeople(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blog, _ := svc.CreateSite(ctx, admin, NewSite{Name: "Blog"})
		bea, err := svc.AddPerson(ctx, admin, "bea@example.com", "given password 1", Access{Role: "admin", Sites: []string{blog.Key}})
		if err != nil {
			t.Fatal(err)
		}
		eddie, _ := svc.AddPerson(ctx, admin, "eddie@example.com", "given password 1", Access{Role: "editor", AllSites: true})

		// Only admins of all sites with a password session manage people.
		beaActor := signIn(t, svc, "bea@example.com", "given password 1")
		if err := svc.ChangePassword(ctx, beaActor, "given password 1", "bea password 12"); err != nil {
			t.Fatal(err)
		}
		beaActor = signIn(t, svc, "bea@example.com", "bea password 12")
		_, err = svc.People(ctx, beaActor)
		wantKind(t, err, Forbidden)
		_, err = svc.AddPerson(ctx, beaActor, "x@example.com", "given password 1", Access{Role: "editor", AllSites: true})
		wantKind(t, err, Forbidden)
		tok, _ := svc.CreateToken(ctx, admin, "Claude", "write", 0)
		ta, _ := svc.TokenActor(ctx, tok.Secret)
		_, err = svc.AddPerson(ctx, ta, "x@example.com", "given password 1", Access{Role: "editor", AllSites: true})
		wantKind(t, err, Forbidden)
		wantKind(t, svc.RemovePerson(ctx, ta, eddie.ID), Forbidden)

		list, err := svc.People(ctx, admin)
		if err != nil || len(list) != 3 {
			t.Fatalf("people %+v %v", list, err)
		}

		// Changing access takes effect at once, also for tokens.
		beaTok, _ := svc.CreateToken(ctx, beaActor, "Bea's program", "write", 0)
		v, err := svc.SetPersonAccess(ctx, admin, bea.ID, Access{Role: "editor", AllSites: true})
		if err != nil || v.Role != "editor" || !v.AllSites || len(v.Sites) != 0 {
			t.Fatalf("access %+v %v", v, err)
		}
		bt, err := svc.TokenActor(ctx, beaTok.Secret)
		if err != nil || bt.Role != "editor" || !bt.AllSites {
			t.Fatalf("token after access change %+v %v", bt, err)
		}
		_, err = svc.SetPersonAccess(ctx, admin, admin.UserID, Access{Role: "editor", AllSites: true})
		wantKind(t, err, Conflict)

		// The last admin of all sites stays one.
		other, _ := svc.AddPerson(ctx, admin, "olga@example.com", "given password 1", Access{Role: "admin", AllSites: true})
		olga := signIn(t, svc, "olga@example.com", "given password 1")
		if err := svc.ChangePassword(ctx, olga, "given password 1", "olga password 1"); err != nil {
			t.Fatal(err)
		}
		olga = signIn(t, svc, "olga@example.com", "olga password 1")
		if _, err := svc.SetPersonAccess(ctx, olga, admin.UserID, Access{Role: "editor", AllSites: true}); err != nil {
			t.Fatal(err)
		}
		// Ada is an editor now. Every request makes a new actor; even with
		// the one from before, the store keeps the last admin of all sites.
		_, err = svc.SetPersonAccess(ctx, admin, other.ID, Access{Role: "editor", AllSites: true})
		wantKind(t, err, Conflict)
		ada := signIn(t, svc, "ada@example.com", testPassword)
		_, err = svc.SetPersonAccess(ctx, ada, other.ID, Access{Role: "editor", AllSites: true})
		wantKind(t, err, Forbidden)
		_, err = svc.People(ctx, ada)
		wantKind(t, err, Forbidden)
		wantKind(t, svc.RemovePerson(ctx, olga, olga.UserID), Conflict)
		if _, err := svc.SetPersonAccess(ctx, olga, admin.UserID, Access{Role: "admin", AllSites: true}); err != nil {
			t.Fatal(err)
		}
		ada = signIn(t, svc, "ada@example.com", testPassword)
		_, err = svc.SetPersonAccess(ctx, ada, other.ID, Access{Role: "editor", AllSites: true})
		if err != nil {
			t.Fatal(err)
		}
		// Ada is the only admin of all sites again: Olga cannot remove her.
		olga = signIn(t, svc, "olga@example.com", "olga password 1")
		wantKind(t, svc.RemovePerson(ctx, olga, ada.UserID), Forbidden)

		// A new password set by an admin ends their sessions.
		if err := svc.SetPersonPassword(ctx, ada, eddie.ID, "new given pass 1"); err != nil {
			t.Fatal(err)
		}
		_, _, err = svc.SignIn(ctx, Credentials{Email: "eddie@example.com", Password: "given password 1", ClientIP: "203.0.113.9"})
		wantKind(t, err, Unauthenticated)
		ed := signIn(t, svc, "eddie@example.com", "new given pass 1")
		if me, _ := svc.Me(ctx, ed); !me.PasswordChange {
			t.Fatal("no password change required after an admin set it")
		}

		// Removing ends sessions and tokens at once.
		if err := svc.RemovePerson(ctx, ada, bea.ID); err != nil {
			t.Fatal(err)
		}
		_, err = svc.TokenActor(ctx, beaTok.Secret)
		wantKind(t, err, Unauthenticated)
		_, _, err = svc.SignIn(ctx, Credentials{Email: "bea@example.com", Password: "bea password 12", ClientIP: "203.0.113.9"})
		wantKind(t, err, Unauthenticated)
		wantKind(t, svc.RemovePerson(ctx, ada, bea.ID), NotFound)

		acts, _ := svc.Activities(ctx, ada, 100)
		seen := map[string]bool{}
		for _, e := range acts {
			seen[e.Action] = true
		}
		for _, want := range []string{"user.create", "user.access", "user.password-set", "user.delete"} {
			if !seen[want] {
				t.Errorf("no %s in the activity log", want)
			}
		}
	})
}
