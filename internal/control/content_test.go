package control

import (
	"context"
	"strings"
	"testing"

	"github.com/ownlabs-dev/owncms/internal/schema"
	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

// contentSetup is blogSetup with a category on posts, two people and
// posts in every state: published, changed after publishing, a draft,
// archived and in the bin.
func contentSetup(t *testing.T, svc *Service, admin Actor) map[string]Entry {
	t.Helper()
	ctx := context.Background()
	blogSetup(t, svc, admin)
	pt, err := svc.ContentType(ctx, admin, "blog", "post")
	if err != nil {
		t.Fatal(err)
	}
	sc := pt.Schema
	sc.Fields = append(sc.Fields, schema.Field{Key: "category", Kind: schema.Choice, Multiple: true,
		Choices: []schema.ChoiceOption{{Value: "news"}, {Value: "howto"}}})
	if _, err := svc.UpdateContentType(ctx, admin, "blog", "post", ContentTypeChange{Schema: []byte(jsonOf(t, sc))}); err != nil {
		t.Fatal(err)
	}
	out := map[string]Entry{}
	mk := func(name, typ, values string, publish bool) Entry {
		e, err := svc.CreateEntry(ctx, admin, "blog", typ, NewEntry{Values: vals(t, values), Publish: publish})
		if err != nil {
			t.Fatal(name, err)
		}
		out[name] = e
		return e
	}
	ada := mk("ada", "person", `{"name": "Ada"}`, true)
	bob := mk("bob", "person", `{"name": "Bob"}`, false)
	mk("one", "post", `{"title": {"de": "Eins", "en": "One"}, "author": "`+ada.ID+`", "category": ["news"], "price": 1}`, true)
	mk("two", "post", `{"title": {"de": "Zwei"}, "author": "`+bob.ID+`", "category": ["howto", "news"], "price": 2}`, true)
	changed := mk("changed", "post", `{"title": {"de": "Alt"}, "price": 3}`, true)
	if _, err := svc.UpdateEntry(ctx, admin, "blog", changed.ID, EntryChange{Values: vals(t, `{"title": {"de": "Neu"}}`)}); err != nil {
		t.Fatal(err)
	}
	mk("draft", "post", `{"title": {"de": "Entwurf"}}`, false)
	archived := mk("archived", "post", `{"title": {"de": "Archiviert"}}`, true)
	if _, err := svc.ArchiveEntry(ctx, admin, "blog", archived.ID, true, 0, ""); err != nil {
		t.Fatal(err)
	}
	binned := mk("binned", "post", `{"title": {"de": "Weg"}}`, true)
	if err := svc.DeleteEntry(ctx, admin, "blog", binned.ID, ""); err != nil {
		t.Fatal(err)
	}
	return out
}

func slugs(l ContentList) string {
	var s []string
	for _, e := range l.Entries {
		s = append(s, e.Slug)
	}
	return strings.Join(s, ",")
}

func TestContentPublished(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		e := contentSetup(t, svc, admin)

		// Visitors see what is published, never drafts, the archive or the
		// bin; a changed entry with its published values.
		l, err := svc.ContentEntries(ctx, "blog", "", "post", ContentQuery{Sort: "slug"})
		if err != nil {
			t.Fatal(err)
		}
		if slugs(l) != "alt,eins,zwei" || l.Total != 3 || l.Limit != defaultContentPage || l.Preview {
			t.Fatalf("published posts: %s %+v", slugs(l), l)
		}
		if l.Entries[0].Title != "Alt" || l.Entries[0].Status != "" || l.Entries[0].UpdatedAt != nil {
			t.Fatalf("changed entry shows its draft: %+v", l.Entries[0])
		}
		for _, slug := range []string{"entwurf", "archiviert", "weg"} {
			_, err := svc.ContentEntry(ctx, "blog", "", "post", slug, ContentQuery{})
			wantKind(t, err, NotFound)
		}

		// Pages and order.
		l, err = svc.ContentEntries(ctx, "blog", "", "post", ContentQuery{Sort: "-slug", Limit: 2, Offset: 1})
		if err != nil || slugs(l) != "eins,alt" || l.Total != 3 {
			t.Fatalf("page: %s %v", slugs(l), err)
		}
		_, err = svc.ContentEntries(ctx, "blog", "", "post", ContentQuery{Sort: "title"})
		wantKind(t, err, Invalid)

		// One language, falling back to the default one.
		one, err := svc.ContentEntry(ctx, "blog", "", "post", "eins", ContentQuery{Language: "EN"})
		if err != nil || one.Language != "en" || one.Title != "One" || jsonOf(t, one.Values["title"]) != `"One"` {
			t.Fatalf("in English: %+v %v", one, err)
		}
		two, err := svc.ContentEntry(ctx, "blog", "", "post", "zwei", ContentQuery{Language: "en"})
		if err != nil || two.Values["title"] != "Zwei" {
			t.Fatalf("fallback: %+v %v", two, err)
		}
		_, err = svc.ContentEntry(ctx, "blog", "", "post", "zwei", ContentQuery{Language: "fr"})
		wantKind(t, err, Invalid)
		all, err := svc.ContentEntry(ctx, "blog", "", "post", "eins", ContentQuery{})
		if err != nil || jsonOf(t, all.Values["title"]) != `{"de":"Eins","en":"One"}` {
			t.Fatalf("every language: %+v %v", all, err)
		}

		// Filters, also on lists and translatable fields.
		for q, want := range map[string]string{"category=news": "eins,zwei", "category=howto": "zwei", "price=2": "zwei", "title=One": "eins"} {
			k, v, _ := strings.Cut(q, "=")
			lang := ""
			if k == "title" {
				lang = "en"
			}
			l, err := svc.ContentEntries(ctx, "blog", "", "post", ContentQuery{Sort: "slug", Language: lang, Filters: map[string]string{k: v}})
			if err != nil || slugs(l) != want || l.Total != int64(strings.Count(want, ",")+1) {
				t.Errorf("filter %s: %s %v", q, slugs(l), err)
			}
		}
		for _, f := range []map[string]string{{"nope": "x"}, {"price": "two"}, {"body": "x"}} {
			_, err := svc.ContentEntries(ctx, "blog", "", "post", ContentQuery{Filters: f})
			wantKind(t, err, Invalid)
		}

		// References: a published person in place of the id, an
		// unpublished one null.
		one, err = svc.ContentEntry(ctx, "blog", "", "post", "eins", ContentQuery{Resolve: []string{"author"}})
		if err != nil {
			t.Fatal(err)
		}
		if a, ok := one.Values["author"].(ContentEntry); !ok || a.ID != e["ada"].ID || a.Values["name"] != "Ada" {
			t.Fatalf("resolved author: %#v", one.Values["author"])
		}
		two, err = svc.ContentEntry(ctx, "blog", "", "post", "zwei", ContentQuery{Resolve: []string{"author"}})
		if err != nil || two.Values["author"] != nil {
			t.Fatalf("unpublished author: %#v %v", two.Values["author"], err)
		}
		_, err = svc.ContentEntry(ctx, "blog", "", "post", "eins", ContentQuery{Resolve: []string{"title"}})
		wantKind(t, err, Invalid)

		// The outline names the entries without their values.
		o, err := svc.ContentOutline(ctx, "blog", "", "", 2)
		if err != nil || len(o.Types) != 2 || o.Types[1].Key != "post" || o.Types[1].Total != 3 || len(o.Types[1].Entries) != 2 ||
			o.Types[1].Entries[0].Values != nil || o.Types[0].Total != 1 {
			t.Fatalf("outline %+v %v", o, err)
		}

		_, err = svc.ContentEntries(ctx, "nope", "", "post", ContentQuery{})
		wantKind(t, err, NotFound)
		_, err = svc.ContentEntries(ctx, "blog", "", "nope", ContentQuery{})
		wantKind(t, err, NotFound)
	})
}

func TestContentKeys(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		contentSetup(t, svc, admin)
		if _, err := svc.CreateSite(ctx, admin, NewSite{Name: "Other"}); err != nil {
			t.Fatal(err)
		}
		private := false
		if _, err := svc.UpdateSite(ctx, admin, "blog", SiteChange{Public: &private}); err != nil {
			t.Fatal(err)
		}

		// A site that is not public needs a key.
		_, err := svc.ContentIndex(ctx, "blog", "")
		wantKind(t, err, Unauthenticated)

		_, err = svc.CreateContentKey(ctx, admin, "blog", "Website", "write")
		wantKind(t, err, Invalid)
		read, err := svc.CreateContentKey(ctx, admin, "blog", "Website", KeyRead)
		if err != nil || !strings.HasPrefix(read.Secret, ReadKeyPrefix) || read.CreatedBy != "ada@example.com" {
			t.Fatalf("read key %+v %v", read, err)
		}
		preview, err := svc.CreateContentKey(ctx, admin, "blog", "Preview", KeyPreview)
		if err != nil || !strings.HasPrefix(preview.Secret, PreviewKeyPrefix) {
			t.Fatalf("preview key %+v %v", preview, err)
		}
		other, err := svc.CreateContentKey(ctx, admin, "other", "Other website", KeyPreview)
		if err != nil {
			t.Fatal(err)
		}

		l, err := svc.ContentEntries(ctx, "blog", read.Secret, "post", ContentQuery{Sort: "slug"})
		if err != nil || slugs(l) != "alt,eins,zwei" || l.Preview {
			t.Fatalf("with the read key: %s %v", slugs(l), err)
		}
		// The preview key shows drafts and changes, still not the archive
		// or the bin.
		l, err = svc.ContentEntries(ctx, "blog", preview.Secret, "post", ContentQuery{Sort: "slug"})
		if err != nil || slugs(l) != "alt,eins,entwurf,zwei" || !l.Preview {
			t.Fatalf("with the preview key: %s %v", slugs(l), err)
		}
		neu, err := svc.ContentEntry(ctx, "blog", preview.Secret, "post", "alt", ContentQuery{})
		if err != nil || neu.Status != StatusChanged || neu.Title != "Neu" || neu.UpdatedAt == nil {
			t.Fatalf("preview of a changed entry %+v %v", neu, err)
		}
		two, err := svc.ContentEntry(ctx, "blog", preview.Secret, "post", "zwei", ContentQuery{Resolve: []string{"author"}})
		if a, ok := two.Values["author"].(ContentEntry); err != nil || !ok || a.Status != StatusDraft {
			t.Fatalf("preview resolves drafts: %#v %v", two.Values["author"], err)
		}
		_, err = svc.ContentEntry(ctx, "blog", preview.Secret, "post", "archiviert", ContentQuery{})
		wantKind(t, err, NotFound)

		// Keys of another site, made up or revoked do not work.
		for _, k := range []string{other.Secret, ReadKeyPrefix + "nonsense", "ocm_token", "x"} {
			_, err := svc.ContentIndex(ctx, "blog", k)
			wantKind(t, err, Unauthenticated)
		}
		list, err := svc.ContentKeys(ctx, admin, "blog")
		if err != nil || len(list) != 2 || list[0].Name != "Website" || list[0].LastUsedAt == nil || list[1].Kind != KeyPreview {
			t.Fatalf("keys %+v %v", list, err)
		}
		if err := svc.DeleteContentKey(ctx, admin, "blog", read.ID); err != nil {
			t.Fatal(err)
		}
		_, err = svc.ContentIndex(ctx, "blog", read.Secret)
		wantKind(t, err, Unauthenticated)
		wantKind(t, svc.DeleteContentKey(ctx, admin, "blog", other.ID), NotFound)

		// A read-only token reads the keys but makes none; nobody does
		// anything.
		tok, err := svc.CreateToken(ctx, admin, "Reader", "read", 0)
		if err != nil {
			t.Fatal(err)
		}
		ra, err := svc.TokenActor(ctx, tok.Secret)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ContentKeys(ctx, ra, "blog"); err != nil {
			t.Fatal(err)
		}
		_, err = svc.CreateContentKey(ctx, ra, "blog", "x", KeyRead)
		wantKind(t, err, Forbidden)
		_, err = svc.ContentKeys(ctx, Actor{}, "blog")
		wantKind(t, err, Unauthenticated)

		acts, err := svc.Activities(ctx, admin, 3)
		if err != nil || acts[1].Action != "key.delete" || acts[1].Target != "Blog / Website" {
			t.Fatalf("activity %+v %v", acts, err)
		}
	})
}
