package control

import (
	"context"
	"slices"
	"testing"

	"github.com/ownlabs-dev/sesam/v2"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

// person adds a person with the role, on all sites (sites nil) or only on
// sites, and returns their session actor.
func person(t *testing.T, svc *Service, email, role string, sites []string) Actor {
	t.Helper()
	ctx := context.Background()
	au, err := svc.pw.CreateUser(ctx, sesam.NewUser{Email: email}, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.store.CreateUser(ctx, email, au.ID, role, sites, false); err != nil {
		t.Fatal(err)
	}
	secret, _, err := svc.auth.SignIn(ctx, au, sesam.SessionMeta{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := svc.SessionActor(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func siteKeys(list []Site) []string {
	out := []string{}
	for _, s := range list {
		out = append(out, s.Key)
	}
	return out
}

func TestSites(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)

		blog, err := svc.CreateSite(ctx, admin, NewSite{Name: "Mein Blög!", Languages: []string{"de", "en_us"}})
		if err != nil {
			t.Fatal(err)
		}
		if blog.Key != "mein-bloeg" || !slices.Equal(blog.Languages, []string{"de", "en-US"}) || blog.DefaultLanguage != "de" || !blog.Public {
			t.Fatalf("blog %+v", blog)
		}
		shop, err := svc.CreateSite(ctx, admin, NewSite{Name: "Shop", Key: "shop", DefaultLanguage: "fr"})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(shop.Languages, []string{"fr"}) {
			t.Fatalf("shop %+v", shop)
		}
		_, err = svc.CreateSite(ctx, admin, NewSite{Name: "Other shop", Key: "shop"})
		wantKind(t, err, Conflict)
		_, err = svc.CreateSite(ctx, admin, NewSite{Name: "Bad", Key: "-bad"})
		wantKind(t, err, Invalid)
		_, err = svc.CreateSite(ctx, admin, NewSite{Name: "Bad", Languages: []string{"english language"}})
		wantKind(t, err, Invalid)

		list, err := svc.Sites(ctx, admin)
		if err != nil || !slices.Equal(siteKeys(list), []string{"mein-bloeg", "shop"}) {
			t.Fatalf("sites %v %v", siteKeys(list), err)
		}
		if v, err := svc.Site(ctx, admin, "shop"); err != nil || v.ID != shop.ID {
			t.Fatalf("by key %+v %v", v, err)
		}

		// Changes: optimistic concurrency, languages, key.
		name := "Company blog"
		v, err := svc.UpdateSite(ctx, admin, blog.ID, SiteChange{Version: blog.Version, Name: &name})
		if err != nil || v.Name != name || v.Version == blog.Version {
			t.Fatalf("update %+v %v", v, err)
		}
		_, err = svc.UpdateSite(ctx, admin, blog.ID, SiteChange{Version: blog.Version, Name: &name})
		wantKind(t, err, Conflict)
		langs := []string{"en-US"}
		v, err = svc.UpdateSite(ctx, admin, blog.ID, SiteChange{Languages: &langs})
		if err != nil || !slices.Equal(v.Languages, []string{"en-US"}) || v.DefaultLanguage != "en-US" {
			t.Fatalf("languages %+v %v", v, err)
		}
		taken := "shop"
		_, err = svc.UpdateSite(ctx, admin, blog.ID, SiteChange{Key: &taken})
		wantKind(t, err, Conflict)

		wantKind(t, svc.DeleteSite(ctx, admin, shop.ID, "wrong"), Invalid)
		if err := svc.DeleteSite(ctx, admin, shop.ID, "Shop"); err != nil {
			t.Fatal(err)
		}
		_, err = svc.Site(ctx, admin, "shop")
		wantKind(t, err, NotFound)
	})
}

func TestSitePermissions(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blog, _ := svc.CreateSite(ctx, admin, NewSite{Name: "Blog"})
		shop, _ := svc.CreateSite(ctx, admin, NewSite{Name: "Shop"})

		blogAdmin := person(t, svc, "bea@example.com", store.RoleAdmin, []string{blog.ID})
		editor := person(t, svc, "eddie@example.com", store.RoleEditor, nil)
		blogEditor := person(t, svc, "eli@example.com", store.RoleEditor, []string{blog.ID})

		// What each one sees.
		for _, c := range []struct {
			a    Actor
			want []string
		}{{admin, []string{"blog", "shop"}}, {blogAdmin, []string{"blog"}}, {editor, []string{"blog", "shop"}}, {blogEditor, []string{"blog"}}} {
			list, err := svc.Sites(ctx, c.a)
			if err != nil || !slices.Equal(siteKeys(list), c.want) {
				t.Fatalf("%s sees %v %v", c.a.Name, siteKeys(list), err)
			}
		}
		// Another site is not found, not forbidden.
		_, err := svc.Site(ctx, blogAdmin, "shop")
		wantKind(t, err, NotFound)
		wantKind(t, svc.DeleteSite(ctx, blogAdmin, shop.ID, "Shop"), NotFound)

		// An admin of some sites changes their sites, but adds and deletes none.
		name := "Our blog"
		if _, err := svc.UpdateSite(ctx, blogAdmin, "blog", SiteChange{Name: &name}); err != nil {
			t.Fatal(err)
		}
		_, err = svc.CreateSite(ctx, blogAdmin, NewSite{Name: "More"})
		wantKind(t, err, Forbidden)
		wantKind(t, svc.DeleteSite(ctx, blogAdmin, blog.ID, "Our blog"), Forbidden)
		_, err = svc.Activities(ctx, blogAdmin, 10)
		wantKind(t, err, Forbidden)

		// Editors change no site settings.
		_, err = svc.UpdateSite(ctx, editor, "shop", SiteChange{Name: &name})
		wantKind(t, err, Forbidden)
		_, err = svc.CreateSite(ctx, editor, NewSite{Name: "More"})
		wantKind(t, err, Forbidden)

		// A token acts with its person's sites; a read token changes nothing.
		tok, err := svc.CreateToken(ctx, blogAdmin, "Claude", "write", 0)
		if err != nil {
			t.Fatal(err)
		}
		ta, err := svc.TokenActor(ctx, tok.Secret)
		if err != nil || ta.AllSites || !ta.seesSite(blog.ID) || ta.seesSite(shop.ID) {
			t.Fatalf("token actor %+v %v", ta, err)
		}
		ro, _ := svc.CreateToken(ctx, admin, "Reader", "read", 0)
		ra, _ := svc.TokenActor(ctx, ro.Secret)
		if _, err := svc.Sites(ctx, ra); err != nil {
			t.Fatal(err)
		}
		_, err = svc.CreateSite(ctx, ra, NewSite{Name: "More"})
		wantKind(t, err, Forbidden)

		// Deleting a site takes it from the people limited to it.
		if err := svc.DeleteSite(ctx, admin, blog.ID, "Our blog"); err != nil {
			t.Fatal(err)
		}
		me, err := svc.Me(ctx, blogEditor)
		if err != nil || me.AllSites || len(me.Sites) != 0 {
			t.Fatalf("after delete %+v %v", me, err)
		}

		var nobody Actor
		_, err = svc.Sites(ctx, nobody)
		wantKind(t, err, Unauthenticated)
	})
}

func TestKeyFromName(t *testing.T) {
	for in, want := range map[string]string{
		"Mein Blög!": "mein-bloeg", "  Hello   World ": "hello-world", "!!!": "site", "Café 2026": "cafe-2026",
	} {
		if got := keyFromName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"EN": "en", "de_ch": "de-CH", "zh-hant-tw": "zh-Hant-TW"} {
		if got, ok := normalizeLanguage(in); !ok || got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
