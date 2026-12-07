package control

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

func vals(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// blogSetup makes a site with German and English and the content types
// person and post (a post has a required translatable title, a text and an
// author).
func blogSetup(t *testing.T, svc *Service, admin Actor) {
	t.Helper()
	ctx := context.Background()
	if _, err := svc.CreateSite(ctx, admin, NewSite{Name: "Blog", Languages: []string{"de", "en"}}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []NewContentType{
		{Key: "person", Name: "Person", Schema: []byte(`{"fields": [{"key": "name", "kind": "text", "required": true}]}`)},
		{Key: "post", Name: "Post", Schema: []byte(`{"fields": [
		  {"key": "title", "kind": "text", "required": true, "translatable": true},
		  {"key": "body", "kind": "markdown", "translatable": true},
		  {"key": "author", "kind": "reference", "types": ["person"]},
		  {"key": "price", "kind": "number"}]}`)},
	} {
		if _, err := svc.CreateContentType(ctx, admin, "blog", n); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEntryLifecycle(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)

		// A draft may be incomplete; publishing needs the required fields.
		e, err := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"title": {"en": "Hello world"}}`), Reason: "first post"})
		if err != nil {
			t.Fatal(err)
		}
		if e.Status != StatusDraft || e.Slug != "hello-world" || e.Title != "Hello world" || e.Published != nil || e.UpdatedBy != "ada@example.com" {
			t.Fatalf("draft %+v", e)
		}
		_, err = svc.PublishEntry(ctx, admin, "blog", e.ID, 0, "")
		wantKind(t, err, Invalid)

		// Merging: one language added, the other kept; null removes.
		e, err = svc.UpdateEntry(ctx, admin, "blog", e.ID, EntryChange{Version: e.Version, Values: vals(t, `{"title": {"de": "Hallo Welt"}, "price": 3}`)})
		if err != nil {
			t.Fatal(err)
		}
		if got := jsonOf(t, e.Values); got != `{"price":3,"title":{"de":"Hallo Welt","en":"Hello world"}}` {
			t.Fatalf("merged %s", got)
		}
		e, err = svc.UpdateEntry(ctx, admin, "blog", e.ID, EntryChange{Values: vals(t, `{"price": null, "title": {"en": null}}`)})
		if err != nil || jsonOf(t, e.Values) != `{"title":{"de":"Hallo Welt"}}` {
			t.Fatalf("removed %s %v", jsonOf(t, e.Values), err)
		}
		_, err = svc.UpdateEntry(ctx, admin, "blog", e.ID, EntryChange{Version: 1, Values: vals(t, `{"price": 1}`)})
		wantKind(t, err, Conflict)
		_, err = svc.UpdateEntry(ctx, admin, "blog", e.ID, EntryChange{Values: vals(t, `{"title": {"fr": "Salut"}}`)})
		wantKind(t, err, Invalid)

		// Publish, change, publish again.
		e, err = svc.PublishEntry(ctx, admin, "blog", e.ID, e.Version, "ready")
		if err != nil || e.Status != StatusPublished || e.PublishedAt == nil {
			t.Fatalf("published %+v %v", e, err)
		}
		e, _ = svc.UpdateEntry(ctx, admin, "blog", e.ID, EntryChange{Values: vals(t, `{"body": {"de": "**Neu**"}}`)})
		if e.Status != StatusChanged || jsonOf(t, e.Published) != `{"title":{"de":"Hallo Welt"}}` {
			t.Fatalf("changed %+v", e)
		}
		e, _ = svc.PublishEntry(ctx, admin, "blog", e.ID, 0, "")
		if e.Status != StatusPublished {
			t.Fatalf("republished %s", e.Status)
		}
		e, err = svc.UnpublishEntry(ctx, admin, "blog", e.ID, 0, "")
		if err != nil || e.Status != StatusDraft || e.Published != nil {
			t.Fatalf("unpublished %+v %v", e, err)
		}

		// By "<type>/<slug>", and slugs from titles.
		if v, err := svc.Entry(ctx, admin, "blog", "post/hello-world"); err != nil || v.ID != e.ID {
			t.Fatalf("by slug %+v %v", v, err)
		}
		a, _ := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"title": {"de": "Grüße aus Köln"}}`)})
		b, _ := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"title": {"de": "Grüße aus Köln"}}`)})
		if a.Slug != "gruesse-aus-koeln" || b.Slug != "gruesse-aus-koeln-2" {
			t.Fatalf("slugs %q %q", a.Slug, b.Slug)
		}
		_, err = svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Slug: "gruesse-aus-koeln", Values: map[string]any{}})
		wantKind(t, err, Conflict)
		_, err = svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Slug: "Bad Slug", Values: map[string]any{}})
		wantKind(t, err, Invalid)

		// Published right away needs a complete entry too.
		_, err = svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"title": {"en": "only English"}}`), Publish: true})
		wantKind(t, err, Invalid)
		p, err := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"title": {"de": "Sofort"}}`), Publish: true})
		if err != nil || p.Status != StatusPublished {
			t.Fatalf("published at once %+v %v", p, err)
		}

		// Lists.
		list, err := svc.Entries(ctx, admin, "blog", "post", EntryQuery{})
		if err != nil || list.Total != 4 || list.Entries[0].ID != p.ID {
			t.Fatalf("list %d %v", list.Total, err)
		}
		list, _ = svc.Entries(ctx, admin, "blog", "post", EntryQuery{Status: StatusPublished})
		if list.Total != 1 {
			t.Fatalf("published list %d", list.Total)
		}

		// Archive and back.
		arch, err := svc.ArchiveEntry(ctx, admin, "blog", p.ID, true, 0, "old")
		if err != nil || arch.Status != StatusArchived || arch.Published != nil {
			t.Fatalf("archived %+v %v", arch, err)
		}
		list, _ = svc.Entries(ctx, admin, "blog", "post", EntryQuery{})
		if list.Total != 3 {
			t.Fatalf("list without archived %d", list.Total)
		}
		if arch, _ = svc.ArchiveEntry(ctx, admin, "blog", p.ID, false, 0, ""); arch.Status != StatusDraft {
			t.Fatalf("unarchived %s", arch.Status)
		}

		// The bin: delete, list, slug taken meanwhile, restore.
		if err := svc.DeleteEntry(ctx, admin, "blog", a.ID, "duplicate"); err != nil {
			t.Fatal(err)
		}
		_, err = svc.UpdateEntry(ctx, admin, "blog", a.ID, EntryChange{Values: map[string]any{}})
		wantKind(t, err, Conflict)
		bin, _ := svc.Entries(ctx, admin, "blog", "post", EntryQuery{Status: StatusDeleted})
		if bin.Total != 1 || bin.Entries[0].Status != StatusDeleted {
			t.Fatalf("bin %+v", bin)
		}
		taken, err := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Slug: "gruesse-aus-koeln", Values: map[string]any{}})
		if err != nil {
			t.Fatal(err)
		}
		_, err = svc.RestoreEntry(ctx, admin, "blog", a.ID)
		wantKind(t, err, Conflict)
		if err := svc.DeleteEntry(ctx, admin, "blog", taken.ID, ""); err != nil {
			t.Fatal(err)
		}
		r, err := svc.RestoreEntry(ctx, admin, "blog", a.ID)
		if err != nil || r.Status != StatusDraft {
			t.Fatalf("restored %+v %v", r, err)
		}
	})
}

func TestEntryReferences(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)
		ada, _ := svc.CreateEntry(ctx, admin, "blog", "person", NewEntry{Values: vals(t, `{"name": "Ada"}`)})
		post, _ := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"title": {"de": "Erster"}}`)})

		_, err := svc.UpdateEntry(ctx, admin, "blog", post.ID, EntryChange{Values: map[string]any{"author": "nope"}})
		wantKind(t, err, Invalid)
		_, err = svc.UpdateEntry(ctx, admin, "blog", post.ID, EntryChange{Values: map[string]any{"author": post.ID}})
		wantKind(t, err, Invalid) // a post, the field takes persons
		if _, err := svc.UpdateEntry(ctx, admin, "blog", post.ID, EntryChange{Values: map[string]any{"author": ada.ID}}); err != nil {
			t.Fatal(err)
		}
	})
}

// An entry is named by its id or "<type>/<slug>"; a bare slug is not
// found, and the answer says how to name it.
func TestEntryNamedBySlugAlone(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)
		post, err := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Slug: "composting", Values: vals(t, `{"title": {"de": "Kompost"}}`)})
		if err != nil {
			t.Fatal(err)
		}
		for _, ref := range []string{post.ID, "post/composting"} {
			if got, err := svc.Entry(ctx, admin, "blog", ref); err != nil || got.ID != post.ID {
				t.Fatalf("Entry(%q) = %v, %v", ref, got.ID, err)
			}
		}
		_, err = svc.Entry(ctx, admin, "blog", "composting")
		wantKind(t, err, NotFound)
		if msg := err.Error(); !strings.Contains(msg, `"composting"`) || !strings.Contains(msg, `"<type>/<slug>"`) {
			t.Errorf("the answer to a bare slug does not say how to name an entry: %q", msg)
		}
		_, err = svc.Entry(ctx, admin, "blog", "post/nothing")
		wantKind(t, err, NotFound)
	})
}

func TestEntryPermissionsAndBin(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)
		editor := person(t, svc, "eddie@example.com", store.RoleEditor, nil)
		e, err := svc.CreateEntry(ctx, editor, "blog", "post", NewEntry{Values: vals(t, `{"title": {"de": "Von Eddie"}}`), Publish: true})
		if err != nil || e.CreatedBy != "eddie@example.com" {
			t.Fatalf("editor writes %+v %v", e, err)
		}
		tok, _ := svc.CreateToken(ctx, editor, "Claude", "write", 0)
		ta, _ := svc.TokenActor(ctx, tok.Secret)
		e, err = svc.UpdateEntry(ctx, ta, "blog", e.ID, EntryChange{Values: vals(t, `{"body": {"de": "Text"}}`), Reason: "add text"})
		if err != nil || e.UpdatedBy != "eddie@example.com via token Claude" {
			t.Fatalf("token writes %+v %v", e, err)
		}
		ro, _ := svc.CreateToken(ctx, admin, "Reader", "read", 0)
		ra, _ := svc.TokenActor(ctx, ro.Secret)
		if _, err := svc.Entry(ctx, ra, "blog", e.ID); err != nil {
			t.Fatal(err)
		}
		_, err = svc.UpdateEntry(ctx, ra, "blog", e.ID, EntryChange{Values: map[string]any{}})
		wantKind(t, err, Forbidden)
		wantKind(t, svc.DeleteEntry(ctx, ra, "blog", e.ID, ""), Forbidden)

		// Another site's entries are not found.
		other, _ := svc.CreateSite(ctx, admin, NewSite{Name: "Shop"})
		shopOnly := person(t, svc, "sam@example.com", store.RoleEditor, []string{other.ID})
		_, err = svc.Entry(ctx, shopOnly, "blog", e.ID)
		wantKind(t, err, NotFound)
		_, err = svc.Entry(ctx, admin, "shop", e.ID)
		wantKind(t, err, NotFound)

		// The bin is emptied after 30 days.
		if err := svc.DeleteEntry(ctx, admin, "blog", e.ID, ""); err != nil {
			t.Fatal(err)
		}
		if n, err := st.PurgeEntries(ctx, time.Now().Add(-binDays*24*time.Hour)); err != nil || n != 0 {
			t.Fatalf("purged early %d %v", n, err)
		}
		if n, err := st.PurgeEntries(ctx, time.Now().Add(time.Hour)); err != nil || n != 1 {
			t.Fatalf("purged %d %v", n, err)
		}
		_, err = svc.Entry(ctx, admin, "blog", e.ID)
		wantKind(t, err, NotFound)
	})
}

func TestTypeChangeAffectsEntries(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)
		e, _ := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"title": {"de": "Hallo", "en": "Hello"}, "price": 3}`), Publish: true})

		// Adding a field is fine.
		withTags := `{"fields": [
		  {"key": "title", "kind": "text", "required": true, "translatable": true},
		  {"key": "body", "kind": "markdown", "translatable": true},
		  {"key": "author", "kind": "reference", "types": ["person"]},
		  {"key": "price", "kind": "number"},
		  {"key": "tags", "kind": "list"}]}`
		if _, err := svc.UpdateContentType(ctx, admin, "blog", "post", ContentTypeChange{Schema: []byte(withTags)}); err != nil {
			t.Fatal(err)
		}
		// Removing price affects the entry: refused without confirm.
		noPrice := `{"fields": [{"key": "title", "kind": "text", "required": true, "translatable": true}]}`
		_, err := svc.UpdateContentType(ctx, admin, "blog", "post", ContentTypeChange{Schema: []byte(noPrice)})
		wantKind(t, err, Conflict)
		if CodeOf(err) != CodeAffectsEntries {
			t.Fatalf("code %q: %v", CodeOf(err), err)
		}
		if _, err := svc.UpdateContentType(ctx, admin, "blog", "post", ContentTypeChange{Schema: []byte(noPrice), Confirm: true}); err != nil {
			t.Fatal(err)
		}
		got, _ := svc.Entry(ctx, admin, "blog", e.ID)
		if jsonOf(t, got.Values) != `{"title":{"de":"Hallo","en":"Hello"}}` || jsonOf(t, got.Published) != `{"title":{"de":"Hallo","en":"Hello"}}` {
			t.Fatalf("after the change %s / %s", jsonOf(t, got.Values), jsonOf(t, got.Published))
		}

		// The site drops English: the next change of the entry drops it too.
		langs := []string{"de"}
		if _, err := svc.UpdateSite(ctx, admin, "blog", SiteChange{Languages: &langs}); err != nil {
			t.Fatal(err)
		}
		got, err = svc.UpdateEntry(ctx, admin, "blog", e.ID, EntryChange{Values: vals(t, `{"title": {"de": "Hallo!"}}`)})
		if err != nil || jsonOf(t, got.Values) != `{"title":{"de":"Hallo!"}}` {
			t.Fatalf("after dropping a language %s %v", jsonOf(t, got.Values), err)
		}

		// Deleting the content type takes its entries with it.
		if err := svc.DeleteContentType(ctx, admin, "blog", "post", "Post"); err != nil {
			t.Fatal(err)
		}
		_, err = svc.Entry(ctx, admin, "blog", e.ID)
		wantKind(t, err, NotFound)
	})
}
