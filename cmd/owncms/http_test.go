package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ownlabs-dev/depot/local"

	"github.com/ownlabs-dev/owncms/internal/api"
	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
	"github.com/ownlabs-dev/owncms/internal/webui"
)

// TestHTTP goes through the whole front door: setup, the session cookie
// with its CSRF header, an access token on the API and on the MCP endpoint.
func TestHTTP(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		media, err := local.New(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		svc, err := control.New(ctx, control.Config{Store: st, Version: "test", Media: media, TempDir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(handler(&api.Server{Control: svc}, svc, webui.Handler(nil), ""))
		defer srv.Close()
		jar, _ := cookiejar.New(nil)
		browser := &http.Client{Jar: jar}

		do := func(c *http.Client, method, path, body string, header map[string]string) (int, string) {
			t.Helper()
			req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
			for k, v := range header {
				req.Header.Set(k, v)
			}
			res, err := c.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			return res.StatusCode, string(b)
		}
		csrf := map[string]string{api.CSRFHeader: "1"}

		if code, body := do(browser, "GET", "/api/session", "", nil); code != 200 || !strings.Contains(body, `"setup_required":true`) {
			t.Fatalf("session before setup: %d %s", code, body)
		}
		setup, _ := json.Marshal(map[string]string{"code": svc.SetupCode(), "email": "ada@example.com", "password": "correct horse battery"})
		if code, body := do(browser, "POST", "/api/setup", string(setup), nil); code != 201 {
			t.Fatalf("setup: %d %s", code, body)
		}
		if code, body := do(browser, "GET", "/api/session", "", nil); code != 200 || !strings.Contains(body, `"email":"ada@example.com"`) {
			t.Fatalf("session: %d %s", code, body)
		}
		// Changing requests with the cookie need the CSRF header.
		if code, _ := do(browser, "POST", "/api/tokens", `{"name":"Claude"}`, nil); code != 403 {
			t.Fatalf("token without CSRF header: %d", code)
		}
		code, body := do(browser, "POST", "/api/tokens", `{"name":"Claude","access":"write"}`, csrf)
		if code != 201 {
			t.Fatalf("token: %d %s", code, body)
		}
		var tok struct {
			Token string `json:"token"`
		}
		json.Unmarshal([]byte(body), &tok)
		bearer := map[string]string{"Authorization": "Bearer " + tok.Token}

		// The token reads the activity log like its person, but manages no
		// tokens.
		if code, body := do(http.DefaultClient, "GET", "/api/activity", "", bearer); code != 200 || !strings.Contains(body, "token.create") {
			t.Fatalf("activity with token: %d %s", code, body)
		}
		if code, _ := do(http.DefaultClient, "POST", "/api/tokens", `{"name":"x"}`, bearer); code != 403 {
			t.Fatalf("token made by a token: %d", code)
		}
		if code, _ := do(http.DefaultClient, "GET", "/api/activity", "", map[string]string{"Authorization": "Bearer ocm_wrong"}); code != 401 {
			t.Fatalf("wrong token: %d", code)
		}

		// MCP: only with a token.
		mcpHeaders := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
		call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"whoami","arguments":{}}}`
		if code, _ := do(http.DefaultClient, "POST", "/api/mcp", call, mcpHeaders); code != 401 {
			t.Fatalf("mcp without token: %d", code)
		}
		mcpHeaders["Authorization"] = bearer["Authorization"]
		init := `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", init, mcpHeaders); code != 200 || !strings.Contains(body, "OwnCMS") {
			t.Fatalf("mcp initialize: %d %s", code, body)
		}
		code, body = do(http.DefaultClient, "POST", "/api/mcp", call, mcpHeaders)
		if code != 200 || !strings.Contains(body, `ada@example.com`) || !strings.Contains(body, `"role":"admin"`) || strings.Contains(body, `"isError":true`) {
			t.Fatalf("mcp whoami: %d %s", code, body)
		}

		// Sites through MCP and the API.
		create := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"create_site","arguments":{"name":"Company blog","languages":["de","en"]}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", create, mcpHeaders); code != 200 || !strings.Contains(body, `"key":"company-blog"`) || strings.Contains(body, `"isError":true`) {
			t.Fatalf("mcp create_site: %d %s", code, body)
		}
		del := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"delete_site","arguments":{"site":"company-blog","confirm":"wrong"}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", del, mcpHeaders); code != 200 || !strings.Contains(body, `"isError":true`) || !strings.Contains(body, "repeat its name") {
			t.Fatalf("mcp delete_site without confirmation: %d %s", code, body)
		}
		if code, body := do(browser, "GET", "/api/sites/company-blog", "", nil); code != 200 || !strings.Contains(body, `"languages":["de","en"]`) {
			t.Fatalf("site over the API: %d %s", code, body)
		}
		// Its content is public: the read API answers without a key.
		if code, body := do(http.DefaultClient, "GET", "/content/company-blog/llms.txt", "", nil); code != 200 || !strings.HasPrefix(body, "# Company blog") {
			t.Fatalf("llms.txt: %d %s", code, body)
		}
		if code, body := do(browser, "POST", "/api/sites/company-blog/keys", `{"name":"Website","kind":"preview"}`, csrf); code != 201 || !strings.Contains(body, `"key":"ocmp_`) {
			t.Fatalf("preview key: %d %s", code, body)
		}
		// A file uploaded in the browser, and one sent by an AI program.
		var form bytes.Buffer
		mw := multipart.NewWriter(&form)
		mw.WriteField("alt.en", "A note")
		fw, _ := mw.CreateFormFile("file", "note.txt")
		fw.Write([]byte("Hello from a file"))
		mw.Close()
		code, body = do(browser, "POST", "/api/sites/company-blog/media", form.String(), map[string]string{api.CSRFHeader: "1", "Content-Type": mw.FormDataContentType()})
		if code != 201 || !strings.Contains(body, `"type":"text/plain"`) || !strings.Contains(body, `"alt":{"en":"A note"}`) {
			t.Fatalf("upload: %d %s", code, body)
		}
		var up struct {
			ID string `json:"id"`
		}
		json.Unmarshal([]byte(body), &up)
		if code, body := do(browser, "GET", "/api/sites/company-blog/media/"+up.ID+"/file", "", nil); code != 200 || body != "Hello from a file" {
			t.Fatalf("file: %d %s", code, body)
		}
		if code, body := do(http.DefaultClient, "GET", "/content/company-blog/media/"+up.ID+"/note.txt", "", nil); code != 200 || body != "Hello from a file" {
			t.Fatalf("file in the read API: %d %s", code, body)
		}
		upload := `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"upload_medium","arguments":{"site":"company-blog","name":"hi.txt","data":"SGk="}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", upload, mcpHeaders); code != 200 || !strings.Contains(body, `\"name\":\"hi.txt\"`) || strings.Contains(body, `"isError":true`) {
			t.Fatalf("mcp upload_medium: %d %s", code, body)
		}
		if code, body := do(browser, "PATCH", "/api/sites/company-blog", `{"version":99,"name":"x"}`, csrf); code != 409 {
			t.Fatalf("stale site change: %d %s", code, body)
		}
		// Content types through MCP: the schema goes in as an object, the
		// entry schema comes back.
		ctype := `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"create_content_type","arguments":{"site":"company-blog","key":"post","name":"Blog post",` +
			`"schema":{"fields":[{"key":"title","kind":"text","required":true,"translatable":true},{"key":"sections","kind":"blocks","allowed_blocks":["hero"]}],` +
			`"blocks":[{"key":"hero","fields":[{"key":"heading","kind":"text"}]}]}}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", ctype, mcpHeaders); code != 200 || strings.Contains(body, `"isError":true`) || !strings.Contains(body, `"label":"Title"`) {
			t.Fatalf("mcp create_content_type: %d %s", code, body)
		}
		desc := `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"describe_content_type","arguments":{"site":"company-blog","type":"post"}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", desc, mcpHeaders); code != 200 || strings.Contains(body, `"isError":true`) || !strings.Contains(body, `"entry_schema"`) || !strings.Contains(body, `"const":"hero"`) {
			t.Fatalf("mcp describe_content_type: %d %s", code, body)
		}
		dsite := `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"describe_site","arguments":{"site":"company-blog"}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", dsite, mcpHeaders); code != 200 || !strings.Contains(body, `"content_types":[{"key":"post"`) {
			t.Fatalf("mcp describe_site: %d %s", code, body)
		}
		if code, body := do(browser, "POST", "/api/sites/company-blog/types", `{"key":"page","name":"Page","schema":{"fields":[{"key":"title","kind":"text","max_lenght":3}]}}`, csrf); code != 400 || !strings.Contains(body, "max_lenght") {
			t.Fatalf("misspelt option over the API: %d %s", code, body)
		}
		if code, body := do(browser, "GET", "/api/sites/company-blog/types/post/entry-schema", "", nil); code != 200 || !strings.Contains(body, `"additionalProperties":false`) {
			t.Fatalf("entry schema over the API: %d %s", code, body)
		}

		// Entries through MCP: a reason is required; values follow the
		// entry schema.
		noReason := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"create_entry","arguments":{"site":"company-blog","type":"post","values":{"title":{"en":"Hello"}}}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", noReason, mcpHeaders); code != 200 || !strings.Contains(body, `"isError":true`) || !strings.Contains(body, "reason") {
			t.Fatalf("mcp create_entry without reason: %d %s", code, body)
		}
		centry := `{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"create_entry","arguments":{"site":"company-blog","type":"post",` +
			`"values":{"title":{"en":"Hello world","de":"Hallo Welt"},"sections":[{"type":"hero","fields":{"heading":"Hi"}}]},"reason":"first post"}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", centry, mcpHeaders); code != 200 || strings.Contains(body, `"isError":true`) || !strings.Contains(body, `"slug":"hallo-welt"`) {
			t.Fatalf("mcp create_entry: %d %s", code, body)
		}
		pub := `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"publish_entry","arguments":{"site":"company-blog","entry":"post/hallo-welt","reason":"the user asked"}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", pub, mcpHeaders); code != 200 || !strings.Contains(body, `"status":"published"`) {
			t.Fatalf("mcp publish_entry: %d %s", code, body)
		}
		if code, body := do(browser, "PATCH", "/api/sites/company-blog/entries/post%2Fhallo-welt", `{"values":{"title":{"de":"Hallo, Welt"}}}`, csrf); code != 200 || !strings.Contains(body, `"status":"changed"`) || !strings.Contains(body, `"updated_by":"ada@example.com"`) {
			t.Fatalf("change over the API: %d %s", code, body)
		}
		if code, body := do(browser, "GET", "/api/sites/company-blog/types/post/entries", "", nil); code != 200 || !strings.Contains(body, `"total":1`) {
			t.Fatalf("list over the API: %d %s", code, body)
		}
		if code, body := do(browser, "POST", "/api/sites/company-blog/entries/post%2Fhallo-welt/unpublish", "", csrf); code != 200 || !strings.Contains(body, `"status":"draft"`) {
			t.Fatalf("unpublish over the API: %d %s", code, body)
		}

		// Tools per content type: listed with the type's fields as input.
		list := `{"jsonrpc":"2.0","id":20,"method":"tools/list","params":{}}`
		code, body = do(http.DefaultClient, "POST", "/api/mcp", list, mcpHeaders)
		if code != 200 || !strings.Contains(body, `"name":"create_company-blog_post"`) || !strings.Contains(body, `"name":"update_company-blog_post"`) || !strings.Contains(body, `"const":"hero"`) {
			t.Fatalf("tools/list with tools per type: %d %s", code, body)
		}
		typed := `{"jsonrpc":"2.0","id":21,"method":"tools/call","params":{"name":"create_company-blog_post","arguments":{"values":{"title":{"de":"Zweiter","en":"Second"}},"reason":"a second post"}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", typed, mcpHeaders); code != 200 || strings.Contains(body, `"isError":true`) || !strings.Contains(body, `"slug":"zweiter"`) {
			t.Fatalf("typed create: %d %s", code, body)
		}
		typedUpd := `{"jsonrpc":"2.0","id":22,"method":"tools/call","params":{"name":"update_company-blog_post","arguments":{"entry":"zweiter","values":{"title":{"en":"Second post"}},"reason":"better title"}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", typedUpd, mcpHeaders); code != 200 || strings.Contains(body, `"isError":true`) || !strings.Contains(body, `"en":"Second post"`) || !strings.Contains(body, `"de":"Zweiter"`) {
			t.Fatalf("typed update by short name: %d %s", code, body)
		}
		typedBad := `{"jsonrpc":"2.0","id":23,"method":"tools/call","params":{"name":"create_company-blog_post","arguments":{"values":{"nope":1},"reason":"x"}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", typedBad, mcpHeaders); code != 200 || !strings.Contains(body, `"isError":true`) || !strings.Contains(body, `no field \"nope\"`) {
			t.Fatalf("typed create with a wrong field: %d %s", code, body)
		}

		// Revisions through MCP and the API.
		hist := `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"list_revisions","arguments":{"site":"company-blog","entry":"post/hallo-welt"}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", hist, mcpHeaders); code != 200 || strings.Contains(body, `"isError":true`) || !strings.Contains(body, `"total":4`) || !strings.Contains(body, `"reason":"first post"`) {
			t.Fatalf("mcp list_revisions: %d %s", code, body)
		}
		dif := `{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"diff_revisions","arguments":{"site":"company-blog","entry":"post/hallo-welt","from":2,"to":3}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", dif, mcpHeaders); code != 200 || strings.Contains(body, `"isError":true`) || !strings.Contains(body, `"before":"Hallo Welt"`) || !strings.Contains(body, `"after":"Hallo, Welt"`) {
			t.Fatalf("mcp diff_revisions: %d %s", code, body)
		}
		rev := `{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"revert_entry","arguments":{"site":"company-blog","entry":"post/hallo-welt","revision":1,"reason":"the user wants the first text back"}}}`
		if code, body := do(http.DefaultClient, "POST", "/api/mcp", rev, mcpHeaders); code != 200 || strings.Contains(body, `"isError":true`) || !strings.Contains(body, `"de":"Hallo Welt"`) {
			t.Fatalf("mcp revert_entry: %d %s", code, body)
		}
		if code, body := do(browser, "GET", "/api/sites/company-blog/entries/post%2Fhallo-welt/revisions/5", "", nil); code != 200 || !strings.Contains(body, `"action":"revert"`) {
			t.Fatalf("revision over the API: %d %s", code, body)
		}

		if code, _ := do(browser, "DELETE", "/api/sites/company-blog", `{"confirm":"Company blog"}`, csrf); code != 204 {
			t.Fatalf("delete site: %d", code)
		}

		if code, _ := do(browser, "DELETE", "/api/session", "", csrf); code != 204 {
			t.Fatalf("sign out: %d", code)
		}
		if code, body := do(browser, "GET", "/api/session", "", nil); code != 200 || !strings.Contains(body, `"user":null`) {
			t.Fatalf("session after sign out: %d %s", code, body)
		}
	})
}

func TestParsePublicURL(t *testing.T) {
	for in, want := range map[string]string{"": "", "https://cms.example.com/": "https://cms.example.com", "http://localhost:8080": "http://localhost:8080"} {
		if got, err := parsePublicURL(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"cms.example.com", "ftp://x", "https://x/?a=b", "https://user@x"} {
		if _, err := parsePublicURL(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}
