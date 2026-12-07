package control

import (
	"context"
	"testing"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

// The log says what an entry is about only while that still exists, so
// nothing points to a token, site, person or storage that is gone.
func TestActivityTargets(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		svc, admin := setUp(t, st)
		fakeStorages(t, svc)
		ctx := context.Background()

		if _, err := svc.CreateToken(ctx, admin, "Kept", "write", 0); err != nil {
			t.Fatal(err)
		}
		gone, _ := svc.CreateToken(ctx, admin, "Claude", "write", 0)
		if err := svc.DeleteToken(ctx, admin, gone.Token.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CreateSite(ctx, admin, NewSite{Key: "blog", Name: "Blog"}); err != nil {
			t.Fatal(err)
		}
		shop, err := svc.CreateSite(ctx, admin, NewSite{Key: "shop", Name: "Shop"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.UpdateSite(ctx, admin, shop.ID, SiteChange{Name: new("Shop 2")}); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteSite(ctx, admin, shop.ID, "Shop 2"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.AddPerson(ctx, admin, "eli@example.com", "given password 1", Access{Role: "editor", AllSites: true}); err != nil {
			t.Fatal(err)
		}
		olga, _ := svc.AddPerson(ctx, admin, "olga@example.com", "given password 1", Access{Role: "editor", AllSites: true})
		if _, err := svc.SetPersonAccess(ctx, admin, olga.ID, Access{Role: "admin", AllSites: true}); err != nil {
			t.Fatal(err)
		}
		if err := svc.RemovePerson(ctx, admin, olga.ID); err != nil {
			t.Fatal(err)
		}
		bucket, err := svc.CreateStorage(ctx, admin, NewStorage{Name: "Bucket", Settings: s3Settings("media"), Secrets: StorageSecrets{SecretAccessKey: "right"}, Use: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.UseStorage(ctx, admin, LocalStorageID); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteStorage(ctx, admin, bucket.ID); err != nil {
			t.Fatal(err)
		}
		// Written before the log kept track of what entries are about.
		if err := st.AddActivity(ctx, store.Activity{Actor: "ada@example.com", Action: "token.create", Target: "Old"}); err != nil {
			t.Fatal(err)
		}

		acts, err := svc.Activities(ctx, admin, 100)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, e := range acts {
			got[e.Action+" "+e.Target] = e.TargetKind
		}
		for entry, want := range map[string]string{
			"token.create Kept":            "token",
			"token.create Claude":          "",
			"token.delete Claude":          "",
			"site.create Blog":             "site",
			"site.create Shop":             "",
			"site.update Shop 2":           "",
			"site.delete Shop 2":           "",
			"user.create eli@example.com":  "user",
			"user.create olga@example.com": "",
			"user.access olga@example.com": "",
			"user.delete olga@example.com": "",
			"storage.create Bucket":        "",
			"storage.use Bucket":           "",
			"storage.use Data directory":   "storage",
			"storage.delete Bucket":        "",
			"token.create Old":             "",
			"setup ada@example.com":        "",
		} {
			kind, ok := got[entry]
			if !ok {
				t.Errorf("no entry %q in %v", entry, got)
			} else if kind != want {
				t.Errorf("%s: target kind %q, want %q", entry, kind, want)
			}
		}

		// Another admin does not see Ada's tokens, so they are not pointed to.
		if _, err := svc.AddPerson(ctx, admin, "bea@example.com", "given password 1", Access{Role: "admin", AllSites: true}); err != nil {
			t.Fatal(err)
		}
		bea := signIn(t, svc, "bea@example.com", "given password 1")
		if err := svc.ChangePassword(ctx, bea, "given password 1", "bea password 12"); err != nil {
			t.Fatal(err)
		}
		bea = signIn(t, svc, "bea@example.com", "bea password 12")
		acts, err = svc.Activities(ctx, bea, 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range acts {
			if e.Action == "token.create" && e.TargetKind != "" {
				t.Errorf("%s %s points to another person's token", e.Action, e.Target)
			}
			if e.Action == "site.create" && e.Target == "Blog" && e.TargetKind != "site" {
				t.Errorf("site Blog: target kind %q for another admin", e.TargetKind)
			}
		}
	})
}
