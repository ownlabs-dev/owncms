package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/ownlabs-dev/owncms/internal/control"
)

func TestSearchTool(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.CreateSite(ctx, f.admin, control.NewSite{Name: "Blog", Languages: []string{"en"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateContentType(ctx, f.admin, "blog", control.NewContentType{Key: "post", Name: "Post",
		Schema: []byte(`{"fields": [{"key": "title", "kind": "text"}, {"key": "body", "kind": "markdown"}]}`)}); err != nil {
		t.Fatal(err)
	}
	for _, v := range []map[string]any{{"title": "Lighthouses", "body": "On the *coast*."}, {"title": "Harbours", "body": "Ships."}} {
		if _, err := f.svc.CreateEntry(ctx, f.admin, "blog", "post", control.NewEntry{Values: v}); err != nil {
			t.Fatal(err)
		}
	}
	read := f.token("read")
	tools := f.call(read, listTools)
	if !strings.Contains(tools, `"name":"search"`) || !strings.Contains(tools, `"readOnlyHint":true`) {
		t.Fatalf("tools/list: %s", tools)
	}
	got := f.call(read, callTool("search", `{"site": "blog", "query": "coast"}`))
	if strings.Contains(got, `"isError":true`) || !strings.Contains(got, `"slug":"lighthouses"`) || !strings.Contains(got, `"snippet":"On the coast."`) ||
		!strings.Contains(got, `"status":"draft"`) || !strings.Contains(got, `"total":1`) || strings.Contains(got, "harbours") {
		t.Fatalf("search: %s", got)
	}
	got = f.call(read, callTool("search", `{"site": "blog", "query": "coast", "status": "published"}`))
	if !strings.Contains(got, `"total":0`) {
		t.Fatalf("published: %s", got)
	}
	for _, q := range []string{`\"coast`, `NEAR(coast ships)`, `coast*`, `a:b & !c | d`} {
		if got := f.call(read, callTool("search", `{"site": "blog", "query": "`+q+`"}`)); strings.Contains(got, `"isError":true`) {
			t.Errorf("%s: %s", q, got)
		}
	}
	got = f.call(read, callTool("search", `{"site": "blog", "query": " "}`))
	if !strings.Contains(got, `"isError":true`) || !strings.Contains(got, "The search text is empty") {
		t.Fatalf("empty: %s", got)
	}
	got = f.call(read, callTool("search", `{"site": "nope", "query": "coast"}`))
	if !strings.Contains(got, `"isError":true`) || !strings.Contains(got, "not found") {
		t.Fatalf("unknown site: %s", got)
	}
}
