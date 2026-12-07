package mcp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ablage/memstore"
	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/store"
)

type fixture struct {
	t     *testing.T
	svc   *control.Service
	admin control.Actor
	srv   *httptest.Server
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	st, err := store.New(memstore.New())
	if err != nil {
		t.Fatal(err)
	}
	box, err := panzerschrank.New(panzerschrank.GenerateKey())
	if err != nil {
		t.Fatal(err)
	}
	// Webhooks may call the tests' own servers.
	svc, err := control.New(ctx, control.Config{Store: st, Secrets: box, Version: "test", WebhooksAllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	_, secret, err := svc.Setup(ctx, svc.SetupCode(), control.Credentials{Email: "ada@example.com", Password: "correct horse battery", ClientIP: "192.0.2.1"})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := svc.SessionActor(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Handler(svc))
	t.Cleanup(srv.Close)
	return &fixture{t: t, svc: svc, admin: admin, srv: srv}
}

func (f *fixture) token(access string) string {
	f.t.Helper()
	tok, err := f.svc.CreateToken(context.Background(), f.admin, "Claude "+access, access, 0)
	if err != nil {
		f.t.Fatal(err)
	}
	return tok.Secret
}

func (f *fixture) call(token, body string) string {
	f.t.Helper()
	req, _ := http.NewRequest("POST", f.srv.URL+Path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

const listTools = `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`

func callTool(name, args string) string {
	return `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}

func TestTypedTools(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.CreateSite(ctx, f.admin, control.NewSite{Name: "Blog", Languages: []string{"de", "en"}}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []control.NewContentType{
		{Key: "post", Name: "Post", Schema: []byte(`{"fields": [{"key": "title", "kind": "text", "translatable": true}]}`)},
		{Key: "person", Name: "Person", Schema: []byte(`{"fields": [{"key": "name", "kind": "text"}]}`)},
		{Key: "a_type_with_a_name_that_is_far_too_long_for_a_tool_of_its_own", Name: "Long", Schema: []byte(`{"fields": [{"key": "x", "kind": "text"}]}`)},
	} {
		if _, err := f.svc.CreateContentType(ctx, f.admin, "blog", n); err != nil {
			t.Fatal(err)
		}
	}
	write := f.token("write")
	tools := f.call(write, listTools)
	for _, want := range []string{`"create_blog_post"`, `"update_blog_post"`, `"create_blog_person"`, `"create_entry"`} {
		if !strings.Contains(tools, want) {
			t.Errorf("tools/list lacks %s", want)
		}
	}
	if strings.Contains(tools, "far_too_long") {
		t.Error("a tool name over 64 characters was listed")
	}

	// Read tokens get no tools that write.
	if got := f.call(f.token("read"), listTools); strings.Contains(got, "create_blog_post") || !strings.Contains(got, "list_entries") {
		t.Error("read token: tools per type listed, or fixed tools missing")
	}

	// The update tool of one type does not touch an entry of another.
	ada := f.call(write, callTool("create_blog_person", `{"values": {"name": "Ada"}, "reason": "a person"}`))
	if strings.Contains(ada, `"isError":true`) {
		t.Fatal(ada)
	}
	got := f.call(write, callTool("update_blog_post", `{"entry": "ada", "values": {"title": {"de": "x"}}, "reason": "wrong tool"}`))
	if !strings.Contains(got, `"isError":true`) || !strings.Contains(got, `no Post with the short name or id \"ada\"`) {
		t.Fatalf("short name of another type: %s", got)
	}
	person, err := f.svc.Entry(ctx, f.admin, "blog", "person/ada")
	if err != nil {
		t.Fatal(err)
	}
	got = f.call(write, callTool("update_blog_post", `{"entry": "`+person.ID+`", "values": {"title": {"de": "x"}}, "reason": "wrong tool"}`))
	if !strings.Contains(got, `"isError":true`) || !strings.Contains(got, "another content type") {
		t.Fatalf("id of another type: %s", got)
	}
	person, err = f.svc.Entry(ctx, f.admin, "blog", "person/ada")
	if err != nil || person.Version != 1 {
		t.Fatalf("the person was changed: %+v %v", person, err)
	}

	// A content type added now has its tools at the next request.
	if _, err := f.svc.CreateContentType(ctx, f.admin, "blog", control.NewContentType{Key: "page", Name: "Page",
		Schema: []byte(`{"fields": [{"key": "title", "kind": "text"}]}`)}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.call(write, listTools), `"create_blog_page"`) {
		t.Fatal("a new content type has no tools")
	}

	// What one request costs, with the tools of four content types made
	// for it: a bound to notice if it grows by an order of magnitude.
	start := time.Now()
	for range 20 {
		f.call(write, listTools)
	}
	if per := time.Since(start) / 20; per > 250*time.Millisecond && !raceOn {
		t.Errorf("tools/list takes %v per request", per)
	} else {
		t.Logf("tools/list: %v per request", per)
	}
}
