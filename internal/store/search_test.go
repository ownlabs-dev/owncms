package store

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSearchTerms(t *testing.T) {
	for in, want := range map[string]string{
		"Hello, World!":                 "hello world",
		"Grüße aus Köln – café":         "gruße aus koln cafe",
		`"quoted" NEAR(x y) a:b*`:       "quoted near x y a b",
		"snake_case e-mail 3.14":        "snake case e mail 3 14",
		"日本語のテキスト":                      "日本語のテキスト",
		"  ":                            "",
		strings.Repeat("x", 65) + " ok": "ok",
	} {
		if got := strings.Join(SearchTerms(in), " "); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := cleanTerms([]string{"ok", "a b", `x"`, "Upper", "fine1"}); !slices.Equal(got, []string{"ok", "fine1"}) {
		t.Errorf("clean %q", got)
	}
}

// TestSearchIndexRecreated: an FTS index that is missing (lost, or new
// next to existing documents) is filled from search_docs when SQLite is
// opened.
func TestSearchIndexRecreated(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "owncms.db")
	st, err := OpenSQLite(file)
	if err != nil {
		t.Fatal(err)
	}
	site, err := st.CreateSite(ctx, Site{Key: "blog", Name: "Blog", Languages: []string{"en"}, DefaultLanguage: "en"})
	if err != nil {
		t.Fatal(err)
	}
	typ, err := st.CreateContentType(ctx, ContentType{SiteID: site.ID, Key: "post", Name: "Post", Schema: `{"fields":[]}`})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateEntry(ctx, Entry{SiteID: site.ID, TypeID: typ.ID, Slug: "a", Draft: "{}",
		Search: []SearchDoc{{Lang: "en", Title: "Lighthouse keeper", Body: "A story"}}}, Change{Action: "create"}); err != nil {
		t.Fatal(err)
	}
	q := SearchQuery{SiteID: site.ID, Terms: []string{"lighthouse"}}
	if _, n, err := st.Search(ctx, q); err != nil || n != 1 {
		t.Fatalf("found %d %v", n, err)
	}
	if _, err := st.db.ExecContext(ctx, "DROP TABLE search_fts"); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if st, err = OpenSQLite(file); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if hits, n, err := st.Search(ctx, q); err != nil || n != 1 || hits[0].Lang != "en" || !hits[0].InTitle {
		t.Fatalf("after recreating: %v %d %v", hits, n, err)
	}
}
