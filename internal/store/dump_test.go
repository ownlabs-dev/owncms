package store_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

// fill writes some rows of different types: a site (lists, booleans,
// version), a storage, a medium (numbers) and activity.
func fill(t *testing.T, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	site, err := st.CreateSite(ctx, store.Site{Key: "blog", Name: "Blog \"quoted\" <b>", Languages: []string{"en", "de"}, DefaultLanguage: "en", Public: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateStorage(ctx, store.Storage{ID: store.NewID(), Name: "Bucket", Kind: "s3", Settings: `{"kind":"s3"}`, Secret: "sealed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateMedium(ctx, store.Medium{SiteID: site.ID, Name: "a.png", Type: "image/png", Size: 1 << 40, Width: 10, Height: 20,
		Hash: strings.Repeat("ab", 32), Blob: "sites/" + site.ID + "/x", Alt: `{"en":"ä  "}`}); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if err := st.AddActivity(ctx, store.Activity{Actor: "system", Action: "test", Target: string(rune('a' + i))}); err != nil {
			t.Fatal(err)
		}
	}
}

func dump(t *testing.T, st *store.Store) []byte {
	t.Helper()
	var buf bytes.Buffer
	if _, err := st.Dump(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDumpAndLoad(t *testing.T) {
	ctx := context.Background()
	var backends []storetest.Backend
	for _, b := range storetest.Backends() {
		if b.Name != "memory" {
			backends = append(backends, b)
		}
	}
	for _, from := range backends {
		for _, to := range backends {
			t.Run(from.Name+" to "+to.Name, func(t *testing.T) {
				src := from.Open(t)
				fill(t, src)
				d := dump(t, src)
				dst := to.Open(t)
				n, err := dst.Load(ctx, bytes.NewReader(d))
				if err != nil {
					t.Fatal(err)
				}
				if n < 6 {
					t.Fatalf("loaded %d rows", n)
				}
				if again := dump(t, dst); !bytes.Equal(again, d) {
					t.Fatalf("the loaded database dumps differently:\n%s\n---\n%s", d, again)
				}
				sites, err := dst.Sites(ctx, nil)
				if err != nil || len(sites) != 1 || sites[0].Name != "Blog \"quoted\" <b>" || len(sites[0].Languages) != 2 {
					t.Fatalf("sites %+v, %v", sites, err)
				}
				// Not into a database with data, and nothing of a broken dump.
				if _, err := dst.Load(ctx, bytes.NewReader(d)); !errors.Is(err, store.ErrNotEmpty) {
					t.Fatalf("load into a full database: %v", err)
				}
				empty := to.Open(t)
				cut := d[:bytes.LastIndex(d[:len(d)-1], []byte("\n"))+1]
				if _, err := empty.Load(ctx, bytes.NewReader(cut)); err == nil || !strings.Contains(err.Error(), "cut off") {
					t.Fatalf("cut off dump: %v", err)
				}
				if again := dump(t, empty); bytes.Count(again, []byte("\n")) != 2 {
					t.Fatalf("a failed load left rows:\n%s", again)
				}
			})
		}
	}
}

func TestLoadRefusesNewerDumps(t *testing.T) {
	ctx := context.Background()
	st := storetest.Backends()[1].Open(t)
	for _, c := range []struct{ dump, want string }{
		{`{"format":"something","version":1,"tables":[]}`, "not a database dump"},
		{`{"format":"owncms-database-dump","version":2,"tables":[]}`, "format version 2"},
		{`{"format":"owncms-database-dump","version":1,"tables":[{"name":"sites","fields":[{"name":"color","type":"string"}]}]}`, "newer version"},
		{`{"format":"owncms-database-dump","version":1,"tables":[]}` + "\n" + `{"table":"sites","row":{"id":"x"}}`, "does not describe"},
		{`{"format":"owncms-database-dump","version":1,"tables":[]}` + "\n" + `{"end":{"rows":1}}`, "says 1 rows"},
	} {
		if _, err := st.Load(ctx, strings.NewReader(c.dump)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.dump, err, c.want)
		}
	}
}
