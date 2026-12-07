package control

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/owncms/internal/schema"
	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

// searchSetup makes the blog of blogSetup with a content type page (a
// list of tags and blocks with text) and entries to search.
func searchSetup(t *testing.T, svc *Service, admin Actor) map[string]Entry {
	t.Helper()
	ctx := context.Background()
	blogSetup(t, svc, admin)
	if _, err := svc.CreateContentType(ctx, admin, "blog", NewContentType{Key: "page", Name: "Page", Schema: []byte(`{
	  "fields": [
	    {"key": "title", "kind": "text", "translatable": true},
	    {"key": "tags", "kind": "list"},
	    {"key": "content", "kind": "blocks", "translatable": true, "allowed_blocks": ["quote"]}],
	  "blocks": [{"key": "quote", "fields": [{"key": "text", "kind": "markdown"}, {"key": "by", "kind": "text"}]}]}`)}); err != nil {
		t.Fatal(err)
	}
	out := map[string]Entry{}
	mk := func(name, typ, values string, publish bool) Entry {
		t.Helper()
		e, err := svc.CreateEntry(ctx, admin, "blog", typ, NewEntry{Values: vals(t, values), Publish: publish})
		if err != nil {
			t.Fatal(name, err)
		}
		out[name] = e
		return e
	}
	mk("garden", "post", `{"title": {"de": "Gartenarbeit im Frühling", "en": "Gardening in spring"},
		"body": {"de": "Tomaten **pflanzen** und gießen.", "en": "Planting [tomatoes](https://example.com/x) and watering."}}`, true)
	mk("cook", "post", `{"title": {"de": "Kochbuch", "en": "Cookbook"}, "body": {"en": "A soup of tomatoes, onions and garlic."}}`, false)
	changed := mk("changed", "post", `{"title": {"de": "Zwiebelkuchen"}, "body": {"de": "Mit Zwiebeln."}}`, true)
	if _, err := svc.UpdateEntry(ctx, admin, "blog", changed.ID, EntryChange{Values: vals(t, `{"body": {"de": "Mit Knoblauch."}}`)}); err != nil {
		t.Fatal(err)
	}
	mk("page", "page", `{"title": {"de": "Über uns"}, "tags": ["Handwerk", "Familie"],
		"content": {"de": [{"type": "quote", "fields": {"text": "Qualität seit 1990", "by": "Oma Erna"}}]}}`, true)
	archived := mk("archived", "post", `{"title": {"de": "Archivierte Tomaten"}}`, true)
	if _, err := svc.ArchiveEntry(ctx, admin, "blog", archived.ID, true, 0, ""); err != nil {
		t.Fatal(err)
	}
	binned := mk("binned", "post", `{"title": {"de": "Tomaten im Papierkorb"}}`, true)
	if err := svc.DeleteEntry(ctx, admin, "blog", binned.ID, ""); err != nil {
		t.Fatal(err)
	}
	mk("tomato-title", "post", `{"title": {"de": "Salat", "en": "Tomato salad"}, "body": {"en": "Fresh."}}`, true)
	mk("tomato-body", "post", `{"title": {"de": "Notizen", "en": "Kitchen notes"}, "body": {"en": "Tomato, tomato, tomato and more tomato: tomato everywhere."}}`, true)
	return out
}

func found(r SearchResults) string {
	s := []string{}
	for _, e := range r.Results {
		s = append(s, e.Slug)
	}
	slices.Sort(s)
	return strings.Join(s, ",")
}

func TestSearch(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		es := searchSetup(t, svc, admin)
		search := func(q SearchQuery) SearchResults {
			t.Helper()
			r, err := svc.Search(ctx, admin, "blog", q)
			if err != nil {
				t.Fatal(q.Text, err)
			}
			return r
		}
		for _, c := range []struct {
			q    SearchQuery
			want string
		}{
			// Words, whole or the start of one, in any letter case.
			{SearchQuery{Text: "Gartenarbeit"}, "gartenarbeit-im-fruehling"},
			{SearchQuery{Text: "garten"}, "gartenarbeit-im-fruehling"},
			{SearchQuery{Text: "TOMAT"}, "gartenarbeit-im-fruehling,kochbuch,notizen,salat"},
			// Every word must match.
			{SearchQuery{Text: "tomatoes garlic"}, "kochbuch"},
			{SearchQuery{Text: "tomatoes zebra"}, ""},
			// Accents do not matter; links count with their text only.
			{SearchQuery{Text: "fruhling"}, "gartenarbeit-im-fruehling"},
			{SearchQuery{Text: "Frühling"}, "gartenarbeit-im-fruehling"},
			{SearchQuery{Text: "example"}, ""},
			// Languages.
			{SearchQuery{Text: "planting", Language: "en"}, "gartenarbeit-im-fruehling"},
			{SearchQuery{Text: "planting", Language: "de"}, ""},
			{SearchQuery{Text: "pflanzen", Language: "DE"}, "gartenarbeit-im-fruehling"},
			// Lists and blocks.
			{SearchQuery{Text: "handwerk"}, "ueber-uns"},
			{SearchQuery{Text: "qualitat 1990"}, "ueber-uns"},
			{SearchQuery{Text: "erna"}, "ueber-uns"},
			// One content type.
			{SearchQuery{Text: "uber", Type: "page"}, "ueber-uns"},
			{SearchQuery{Text: "uber", Type: "post"}, ""},
			// Drafts by default, published values on request.
			{SearchQuery{Text: "knoblauch"}, "zwiebelkuchen"},
			{SearchQuery{Text: "knoblauch", Status: StatusPublished}, ""},
			{SearchQuery{Text: "zwiebeln", Status: StatusPublished}, "zwiebelkuchen"},
			{SearchQuery{Text: "kochbuch", Status: StatusPublished}, ""},
			// Never archived entries or those in the bin.
			{SearchQuery{Text: "archivierte"}, ""},
			{SearchQuery{Text: "papierkorb"}, ""},
			// Only signs: nothing to look for.
			{SearchQuery{Text: "***"}, ""},
		} {
			if got := found(search(c.q)); got != c.want {
				t.Errorf("%+v: found %q, want %q", c.q, got, c.want)
			}
		}

		// Results: the title in the language found, a snippet, the status;
		// one result per entry, title matches first.
		r := search(SearchQuery{Text: "planting"})
		if len(r.Results) != 1 || r.Total != 1 {
			t.Fatalf("one result per entry: %+v", r)
		}
		if g := r.Results[0]; g.Title != "Gardening in spring" || g.Language != "en" || g.Type != "post" || g.Status != StatusPublished ||
			g.Snippet != "Planting tomatoes and watering." || g.ID != es["garden"].ID {
			t.Fatalf("result %+v", g)
		}
		r = search(SearchQuery{Text: "tomato"})
		if len(r.Results) != 4 || r.Results[0].Slug != "salat" || r.Results[1].Slug != "notizen" || r.Results[0].Rank <= 0 {
			t.Fatalf("title first: %+v", r.Results)
		}
		// Pages.
		r = search(SearchQuery{Text: "tomat", Limit: 2})
		r2 := search(SearchQuery{Text: "tomat", Limit: 2, Offset: 2})
		if r.Total != 4 || len(r.Results) != 2 || len(r2.Results) != 2 || r.Limit != 2 || r2.Offset != 2 ||
			found(SearchResults{Results: append(r.Results, r2.Results...)}) != "gartenarbeit-im-fruehling,kochbuch,notizen,salat" {
			t.Fatalf("pages %+v %+v", r, r2)
		}

		// Mistakes are named.
		_, err := svc.Search(ctx, admin, "blog", SearchQuery{Text: "  "})
		wantKind(t, err, Invalid)
		_, err = svc.Search(ctx, admin, "blog", SearchQuery{Text: strings.Repeat("a", 201)})
		wantKind(t, err, Invalid)
		_, err = svc.Search(ctx, admin, "blog", SearchQuery{Text: "a b c d e f g h i j k"})
		wantKind(t, err, Invalid)
		_, err = svc.Search(ctx, admin, "blog", SearchQuery{Text: "x", Language: "fr"})
		wantKind(t, err, Invalid)
		_, err = svc.Search(ctx, admin, "blog", SearchQuery{Text: "x", Type: "nope"})
		wantKind(t, err, NotFound)
		_, err = svc.Search(ctx, admin, "blog", SearchQuery{Text: "x", Status: "archived"})
		wantKind(t, err, Invalid)

		// What the query language of a database would read as operators is
		// just text.
		for _, q := range []string{`"`, `"tomat`, `tomat*`, `tomat"*`, `NEAR(tomato salad)`, `title:tomato`, `tomato:*`,
			`tomato & salad`, `tomato | salad`, `!tomato`, `-tomato`, `tomato OR salad`, `tomato AND NOT salad`, `*`, `:*`,
			`'); DROP TABLE search_docs; --`, `\`, `^tomato`, `{title}: tomato`, `tomato <-> salad`, `(tomato`, `$1`, `%`, `_`} {
			r, err := svc.Search(ctx, admin, "blog", SearchQuery{Text: q})
			if err != nil {
				t.Fatalf("%q: %v", q, err)
			}
			// Signs are left out; words such as NEAR and OR are words.
			if (q == `tomato & salad` || q == `tomato | salad` || q == `tomato <-> salad`) && found(r) != "salat" {
				t.Errorf("%q found %q", q, found(r))
			}
		}
	})
}

func TestSearchPermissions(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		searchSetup(t, svc, admin)
		other, _ := svc.CreateSite(ctx, admin, NewSite{Name: "Shop"})
		shopOnly := person(t, svc, "sam@example.com", store.RoleEditor, []string{other.ID})
		_, err := svc.Search(ctx, shopOnly, "blog", SearchQuery{Text: "tomato"})
		wantKind(t, err, NotFound)
		r, err := svc.Search(ctx, shopOnly, "shop", SearchQuery{Text: "tomato"})
		if err != nil || len(r.Results) != 0 {
			t.Fatalf("own site %+v %v", r, err)
		}
		_, err = svc.Search(ctx, Actor{}, "blog", SearchQuery{Text: "tomato"})
		if KindOf(err) != NotFound && KindOf(err) != Unauthenticated {
			t.Fatalf("nobody: %v", err)
		}
		// A read-only token may search, drafts too.
		ro, _ := svc.CreateToken(ctx, admin, "Reader", "read", 0)
		ra, _ := svc.TokenActor(ctx, ro.Secret)
		r, err = svc.Search(ctx, ra, "blog", SearchQuery{Text: "kochbuch"})
		if err != nil || found(r) != "kochbuch" {
			t.Fatalf("read-only token %+v %v", r, err)
		}

		// The read API: published values only; a preview key sees drafts.
		r, err = svc.ContentSearch(ctx, "blog", "", SearchQuery{Text: "zwiebeln"})
		if err != nil || found(r) != "zwiebelkuchen" || r.Preview || r.Results[0].Status != "" {
			t.Fatalf("published %+v %v", r, err)
		}
		for _, q := range []string{"knoblauch", "kochbuch", "archivierte", "papierkorb"} {
			if r, err := svc.ContentSearch(ctx, "blog", "", SearchQuery{Text: q}); err != nil || len(r.Results) != 0 {
				t.Fatalf("%s visible: %+v %v", q, r, err)
			}
		}
		preview, _ := svc.CreateContentKey(ctx, admin, "blog", "Preview", KeyPreview)
		r, err = svc.ContentSearch(ctx, "blog", preview.Secret, SearchQuery{Text: "knoblauch"})
		if err != nil || found(r) != "zwiebelkuchen" || !r.Preview || r.Results[0].Status != StatusChanged {
			t.Fatalf("preview %+v %v", r, err)
		}
		if r, _ := svc.ContentSearch(ctx, "blog", preview.Secret, SearchQuery{Text: "papierkorb"}); len(r.Results) != 0 {
			t.Fatalf("preview sees the bin %+v", r)
		}
		otherKey, _ := svc.CreateContentKey(ctx, admin, "shop", "Shop", KeyPreview)
		_, err = svc.ContentSearch(ctx, "blog", otherKey.Secret, SearchQuery{Text: "knoblauch"})
		wantKind(t, err, Unauthenticated)
		private := false
		if _, err := svc.UpdateSite(ctx, admin, "blog", SiteChange{Public: &private}); err != nil {
			t.Fatal(err)
		}
		_, err = svc.ContentSearch(ctx, "blog", "", SearchQuery{Text: "zwiebeln"})
		wantKind(t, err, Unauthenticated)
	})
}

func TestSearchFollowsChanges(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		es := searchSetup(t, svc, admin)
		find := func(text string, published bool) string {
			t.Helper()
			q := SearchQuery{Text: text}
			if published {
				q.Status = StatusPublished
			}
			r, err := svc.Search(ctx, admin, "blog", q)
			if err != nil {
				t.Fatal(err)
			}
			return found(r)
		}
		cook := es["cook"]

		// Update, publish, unpublish.
		if _, err := svc.UpdateEntry(ctx, admin, "blog", cook.ID, EntryChange{Values: vals(t, `{"body": {"en": "Bread."}}`)}); err != nil {
			t.Fatal(err)
		}
		if find("garlic", false) != "" || find("bread", false) != "kochbuch" {
			t.Fatal("update not followed")
		}
		if _, err := svc.PublishEntry(ctx, admin, "blog", cook.ID, 0, ""); err != nil {
			t.Fatal(err)
		}
		if find("bread", true) != "kochbuch" {
			t.Fatal("publish not followed")
		}
		if _, err := svc.UnpublishEntry(ctx, admin, "blog", cook.ID, 0, ""); err != nil {
			t.Fatal(err)
		}
		if find("bread", true) != "" || find("bread", false) != "kochbuch" {
			t.Fatal("unpublish not followed")
		}
		// Revert to the first revision.
		if _, err := svc.RevertEntry(ctx, admin, "blog", cook.ID, 1, 0, ""); err != nil {
			t.Fatal(err)
		}
		if find("garlic", false) != "kochbuch" || find("bread", false) != "" {
			t.Fatal("revert not followed")
		}

		// Archive and back; the bin and back.
		if _, err := svc.ArchiveEntry(ctx, admin, "blog", es["archived"].ID, false, 0, ""); err != nil {
			t.Fatal(err)
		}
		if find("archivierte", false) != "archivierte-tomaten" || find("archivierte", true) != "" {
			t.Fatal("unarchive not followed")
		}
		if _, err := svc.RestoreEntry(ctx, admin, "blog", es["binned"].ID); err != nil {
			t.Fatal(err)
		}
		if find("papierkorb", false) != "tomaten-im-papierkorb" || find("papierkorb", true) != "tomaten-im-papierkorb" {
			t.Fatal("restore not followed")
		}
		if err := svc.DeleteEntry(ctx, admin, "blog", cook.ID, ""); err != nil {
			t.Fatal(err)
		}
		if find("garlic", false) != "" {
			t.Fatal("delete not followed")
		}
		if _, err := st.PurgeEntries(ctx, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}

		// A new schema: what entries are found by follows it.
		pt, err := svc.ContentType(ctx, admin, "blog", "page")
		if err != nil {
			t.Fatal(err)
		}
		sc := pt.Schema
		sc.Fields = slices.DeleteFunc(sc.Fields, func(f schema.Field) bool { return f.Key == "tags" })
		if _, err := svc.UpdateContentType(ctx, admin, "blog", "page", ContentTypeChange{Schema: []byte(jsonOf(t, sc)), Confirm: true}); err != nil {
			t.Fatal(err)
		}
		if find("handwerk", false) != "" || find("qualitat", false) != "ueber-uns" {
			t.Fatal("schema change not followed")
		}

		// A new language: entries are found in it (by the values of the
		// default language until they are translated).
		langs := []string{"de", "en", "fr"}
		if _, err := svc.UpdateSite(ctx, admin, "blog", SiteChange{Languages: &langs}); err != nil {
			t.Fatal(err)
		}
		if r, err := svc.Search(ctx, admin, "blog", SearchQuery{Text: "qualitat", Language: "fr"}); err != nil || found(r) != "ueber-uns" {
			t.Fatalf("new language %+v %v", r, err)
		}

		// Deleting the site deletes its index.
		site, _ := st.SiteByKey(ctx, "blog")
		if err := svc.DeleteSite(ctx, admin, "blog", "blog"); err != nil {
			t.Fatal(err)
		}
		if hits, total, err := st.Search(ctx, store.SearchQuery{SiteID: site.ID, Terms: []string{"tomat"}}); err != nil || total != 0 || len(hits) != 0 {
			t.Fatalf("after deleting the site %v %d %v", hits, total, err)
		}
		if empty, err := st.SearchIndexEmpty(ctx); err != nil || !empty {
			t.Fatalf("index left %v %v", empty, err)
		}
	})
}

func TestSearchIndexBuiltAtStart(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)
		// Entries written before there was an index have no documents.
		site, _ := st.SiteByKey(ctx, "blog")
		typ, _ := st.ContentType(ctx, site.ID, "post")
		raw := `{"title": {"de": "Alte Zeiten", "en": "Old times"}}`
		if _, err := st.CreateEntry(ctx, store.Entry{SiteID: site.ID, TypeID: typ.ID, Slug: "old", Draft: raw, Published: raw}, store.Change{Action: "create"}); err != nil {
			t.Fatal(err)
		}
		if r, _ := svc.Search(ctx, admin, "blog", SearchQuery{Text: "zeiten"}); len(r.Results) != 0 {
			t.Fatalf("indexed already %+v", r)
		}
		svc = newService(t, st)
		r, err := svc.Search(ctx, admin, "blog", SearchQuery{Text: "zeiten"})
		if err != nil || found(r) != "old" {
			t.Fatalf("after the start %+v %v", r, err)
		}
		if r, _ := svc.ContentSearch(ctx, "blog", "", SearchQuery{Text: "old", Language: "en"}); found(r) != "old" {
			t.Fatalf("published after the start %+v", r)
		}
	})
}

func TestSnippet(t *testing.T) {
	long := strings.Repeat("Lorem ipsum dolor sit amet. ", 20) + "Hier steht das Stichwort mitten im Text. " + strings.Repeat("Und danach noch mehr. ", 20)
	s := snippet(long, []string{"stichwort"})
	if !strings.HasPrefix(s, "…") || !strings.HasSuffix(s, "…") || !strings.Contains(s, "Stichwort mitten") || len([]rune(s)) > snippetRunes+2 {
		t.Fatalf("snippet %q", s)
	}
	if s := snippet("Short text.", []string{"x"}); s != "Short text." {
		t.Fatalf("short %q", s)
	}
	if s := snippet(long, []string{"zzz"}); !strings.HasPrefix(s, "Lorem ipsum") || !strings.HasSuffix(s, "…") {
		t.Fatalf("no match %q", s)
	}
	if got := plainMarkdown("# Title\n\nSee [the docs](https://x.y/z) and ![a cat](cat.png), **bold** `code` <b>x</b>\n- item"); got != "Title\n\nSee the docs and a cat, bold code  x \nitem" {
		t.Fatalf("plain %q", got)
	}
}
