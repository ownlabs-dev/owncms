package control

import (
	"context"
	"strings"
	"testing"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

const postSchema = `{"fields": [
  {"key": "title", "kind": "text", "required": true, "translatable": true},
  {"key": "author", "kind": "reference", "types": ["person"]}
]}`

func TestContentTypes(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		if _, err := svc.CreateSite(ctx, admin, NewSite{Name: "Blog", Languages: []string{"de", "en"}}); err != nil {
			t.Fatal(err)
		}

		// A reference to a type the site does not have is refused.
		_, err := svc.CreateContentType(ctx, admin, "blog", NewContentType{Key: "post", Name: "Post", Schema: []byte(postSchema)})
		wantKind(t, err, Invalid)
		if !strings.Contains(err.Error(), `"person"`) {
			t.Fatalf("message %v", err)
		}
		person, err := svc.CreateContentType(ctx, admin, "blog", NewContentType{Key: "person", Name: "Person",
			Schema: []byte(`{"fields": [{"key": "name", "kind": "text"}, {"key": "boss", "kind": "reference", "types": ["person"]}]}`)})
		if err != nil {
			t.Fatal(err)
		}
		post, err := svc.CreateContentType(ctx, admin, "blog", NewContentType{Key: "Post", Name: "Blog post", Description: "News", Schema: []byte(postSchema)})
		if err != nil {
			t.Fatal(err)
		}
		if post.Key != "post" || post.Site != "blog" || len(post.Schema.Fields) != 2 || post.Schema.Fields[0].Label != "Title" {
			t.Fatalf("post %+v", post)
		}
		_, err = svc.CreateContentType(ctx, admin, "blog", NewContentType{Key: "post", Name: "Again", Schema: []byte(postSchema)})
		wantKind(t, err, Conflict)
		for _, bad := range []NewContentType{
			{Key: "1post", Name: "X", Schema: []byte(postSchema)},
			{Key: "x", Name: "", Schema: []byte(postSchema)},
			{Key: "x", Name: "X", Schema: []byte(`{"fields": [{"key": "a", "kind": "rich"}]}`)},
			{Key: "x", Name: "X", Schema: []byte(`not json`)},
		} {
			_, err := svc.CreateContentType(ctx, admin, "blog", bad)
			wantKind(t, err, Invalid)
		}

		list, err := svc.ContentTypes(ctx, admin, "blog")
		if err != nil || len(list) != 2 || list[0].Key != "post" || list[1].Key != "person" {
			t.Fatalf("list %+v %v", list, err)
		}
		js, err := svc.EntrySchema(ctx, admin, "blog", "post")
		if err != nil {
			t.Fatal(err)
		}
		title := js["properties"].(map[string]any)["title"].(map[string]any)["properties"].(map[string]any)
		if _, ok := title["en"]; !ok || len(title) != 2 {
			t.Fatalf("entry schema languages %v", title)
		}

		// Changes: version, schema, name.
		name := "Article"
		v, err := svc.UpdateContentType(ctx, admin, "blog", "post", ContentTypeChange{Version: post.Version, Name: &name,
			Schema: []byte(`{"fields": [{"key": "title", "kind": "text"}]}`)})
		if err != nil || v.Name != "Article" || len(v.Schema.Fields) != 1 {
			t.Fatalf("update %+v %v", v, err)
		}
		_, err = svc.UpdateContentType(ctx, admin, "blog", "post", ContentTypeChange{Version: post.Version, Name: &name})
		wantKind(t, err, Conflict)

		// Person is referred to by nobody now except itself.
		wantKind(t, svc.DeleteContentType(ctx, admin, "blog", "person", "nope"), Invalid)
		if _, err := svc.UpdateContentType(ctx, admin, "blog", "post", ContentTypeChange{Schema: []byte(postSchema)}); err != nil {
			t.Fatal(err)
		}
		wantKind(t, svc.DeleteContentType(ctx, admin, "blog", "person", "Person"), Conflict)
		if err := svc.DeleteContentType(ctx, admin, "blog", "post", "Article"); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteContentType(ctx, admin, "blog", "person", person.Name); err != nil {
			t.Fatal(err)
		}
		// Deleting the site takes its types with it.
		if _, err := svc.CreateContentType(ctx, admin, "blog", NewContentType{Key: "page", Name: "Page",
			Schema: []byte(`{"fields": [{"key": "title", "kind": "text"}]}`)}); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteSite(ctx, admin, "blog", "Blog"); err != nil {
			t.Fatal(err)
		}
	})
}

func TestContentTypePermissions(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blog, _ := svc.CreateSite(ctx, admin, NewSite{Name: "Blog"})
		if _, err := svc.CreateSite(ctx, admin, NewSite{Name: "Shop"}); err != nil {
			t.Fatal(err)
		}
		page := NewContentType{Key: "page", Name: "Page", Schema: []byte(`{"fields": [{"key": "title", "kind": "text"}]}`)}
		if _, err := svc.CreateContentType(ctx, admin, "shop", page); err != nil {
			t.Fatal(err)
		}

		editor := person(t, svc, "eddie@example.com", store.RoleEditor, nil)
		blogAdmin := person(t, svc, "bea@example.com", store.RoleAdmin, []string{blog.ID})

		// Editors read types but change none.
		if _, err := svc.ContentTypes(ctx, editor, "shop"); err != nil {
			t.Fatal(err)
		}
		_, err := svc.CreateContentType(ctx, editor, "shop", page)
		wantKind(t, err, Forbidden)
		wantKind(t, svc.DeleteContentType(ctx, editor, "shop", "page", "Page"), Forbidden)

		// An admin of some sites works on their sites only.
		if _, err := svc.CreateContentType(ctx, blogAdmin, "blog", page); err != nil {
			t.Fatal(err)
		}
		_, err = svc.ContentTypes(ctx, blogAdmin, "shop")
		wantKind(t, err, NotFound)
		_, err = svc.CreateContentType(ctx, blogAdmin, "shop", page)
		wantKind(t, err, NotFound)

		// A read token reads only.
		tok, _ := svc.CreateToken(ctx, admin, "Reader", "read", 0)
		ra, _ := svc.TokenActor(ctx, tok.Secret)
		if _, err := svc.ContentType(ctx, ra, "shop", "page"); err != nil {
			t.Fatal(err)
		}
		_, err = svc.CreateContentType(ctx, ra, "shop", NewContentType{Key: "other", Name: "Other", Schema: page.Schema})
		wantKind(t, err, Forbidden)
	})
}
