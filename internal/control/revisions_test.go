package control

import (
	"context"
	"strings"
	"testing"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

func actions(list RevisionList) string {
	var a []string
	for _, r := range list.Revisions {
		a = append(a, r.Action)
	}
	return strings.Join(a, ",")
}

func TestRevisions(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)

		e, err := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"title": {"de": "Hallo"}, "body": {"de": "Eins\nZwei"}}`), Reason: "start"})
		if err != nil {
			t.Fatal(err)
		}
		tok, _ := svc.CreateToken(ctx, admin, "Claude", "write", 0)
		claude, _ := svc.TokenActor(ctx, tok.Secret)
		if _, err := svc.UpdateEntry(ctx, claude, "blog", e.ID, EntryChange{Values: vals(t, `{"body": {"de": "Eins\nAnderthalb\nZwei"}, "price": 4}`), Reason: "more text"}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.PublishEntry(ctx, admin, "blog", e.ID, 0, "ready"); err != nil {
			t.Fatal(err)
		}

		list, err := svc.Revisions(ctx, admin, "blog", e.ID, 0, 0)
		if err != nil || list.Total != 3 || actions(list) != "publish,update,create" {
			t.Fatalf("revisions %s %d %v", actions(list), list.Total, err)
		}
		if r := list.Revisions[1]; r.Number != 2 || r.By != "ada@example.com via token Claude" || r.Reason != "more text" || r.Status != StatusDraft {
			t.Fatalf("revision 2 %+v", r)
		}
		if list.Revisions[0].Status != StatusPublished {
			t.Fatalf("revision 3 status %s", list.Revisions[0].Status)
		}

		// The newest change: published, no field changed.
		d, err := svc.DiffRevisions(ctx, admin, "blog", e.ID, 0, 0)
		if err != nil || d.From != 2 || d.To != 3 || len(d.Fields) != 0 || strings.Join(d.Status, ">") != "draft>published" {
			t.Fatalf("diff newest %+v %v", d, err)
		}
		// 1 → 2: the text line by line, and the price.
		d, err = svc.DiffRevisions(ctx, admin, "blog", e.ID, 1, 2)
		if err != nil || len(d.Fields) != 2 {
			t.Fatalf("diff 1-2 %+v %v", d, err)
		}
		body := d.Fields[0]
		if body.Field != "body" || body.Language != "de" || body.Change != "changed" || len(body.Lines) != 3 || body.Lines[1].Op != "+" || body.Lines[1].Text != "Anderthalb" {
			t.Fatalf("body diff %+v", body)
		}
		if price := d.Fields[1]; price.Field != "price" || price.Change != "added" || price.After != float64(4) {
			t.Fatalf("price diff %+v", price)
		}
		// The first revision compared with nothing: everything added.
		d, _ = svc.DiffRevisions(ctx, admin, "blog", e.ID, 0, 1)
		if d.From != 0 || len(d.Fields) != 2 || d.Fields[0].Change != "added" {
			t.Fatalf("diff of the first %+v", d)
		}
		_, err = svc.DiffRevisions(ctx, admin, "blog", e.ID, 9, 0)
		wantKind(t, err, NotFound)

		// Going back is a new revision; the published version stays.
		r, err := svc.RevertEntry(ctx, admin, "blog", e.ID, 1, 0, "")
		if err != nil || r.Status != StatusChanged || jsonOf(t, r.Values) != `{"body":{"de":"Eins\nZwei"},"title":{"de":"Hallo"}}` {
			t.Fatalf("reverted %+v %v", r, err)
		}
		list, _ = svc.Revisions(ctx, admin, "blog", e.ID, 0, 0)
		if list.Total != 4 || list.Revisions[0].Action != "revert" || list.Revisions[0].Reason != "back to revision 1" {
			t.Fatalf("after revert %s %+v", actions(list), list.Revisions[0])
		}
		one, err := svc.Revision(ctx, admin, "blog", e.ID, 3)
		if err != nil || jsonOf(t, one.Published) != `{"body":{"de":"Eins\nAnderthalb\nZwei"},"price":4,"title":{"de":"Hallo"}}` {
			t.Fatalf("revision 3 %+v %v", one, err)
		}

		// Read tokens read the history but go back nowhere.
		ro, _ := svc.CreateToken(ctx, admin, "Reader", "read", 0)
		ra, _ := svc.TokenActor(ctx, ro.Secret)
		if _, err := svc.Revisions(ctx, ra, "blog", e.ID, 0, 0); err != nil {
			t.Fatal(err)
		}
		_, err = svc.RevertEntry(ctx, ra, "blog", e.ID, 1, 0, "")
		wantKind(t, err, Forbidden)

		// Delete, restore and a change of the content type leave revisions.
		if err := svc.DeleteEntry(ctx, admin, "blog", e.ID, "test"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.RestoreEntry(ctx, admin, "blog", e.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.UpdateContentType(ctx, admin, "blog", "post", ContentTypeChange{Confirm: true,
			Schema: []byte(`{"fields": [{"key": "title", "kind": "text", "required": true, "translatable": true}, {"key": "body", "kind": "markdown", "translatable": true}]}`)}); err != nil {
			t.Fatal(err)
		}
		list, _ = svc.Revisions(ctx, admin, "blog", e.ID, 3, 0)
		if actions(list) != "fit,restore,delete" || list.Revisions[0].Reason != "the fields of Post changed" || list.Revisions[2].Status != StatusDeleted {
			t.Fatalf("delete, restore, fit %s %+v", actions(list), list.Revisions)
		}
	})
}

func TestKeepRevisions(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)
		bad := 1
		_, err := svc.UpdateSite(ctx, admin, "blog", SiteChange{KeepRevisions: &bad})
		wantKind(t, err, Invalid)
		keep := 3
		if _, err := svc.UpdateSite(ctx, admin, "blog", SiteChange{KeepRevisions: &keep}); err != nil {
			t.Fatal(err)
		}
		e, _ := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"price": 0}`)})
		for i := 1; i <= 5; i++ {
			if _, err := svc.UpdateEntry(ctx, admin, "blog", e.ID, EntryChange{Values: map[string]any{"price": i}}); err != nil {
				t.Fatal(err)
			}
		}
		list, _ := svc.Revisions(ctx, admin, "blog", e.ID, 0, 0)
		if list.Total != 3 || list.Revisions[0].Number != 6 || list.Revisions[2].Number != 4 {
			t.Fatalf("kept %d, newest %d", list.Total, list.Revisions[0].Number)
		}
		_, err = svc.Revision(ctx, admin, "blog", e.ID, 1)
		wantKind(t, err, NotFound)
	})
}
