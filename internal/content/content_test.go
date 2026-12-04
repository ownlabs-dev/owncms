package content

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ownlabs-dev/ablage/memstore"
	"github.com/ownlabs-dev/depot/local"

	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/schema"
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
	media, err := local.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := control.New(ctx, control.Config{Store: st, Version: "test", Media: media, TempDir: t.TempDir()})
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
	srv := httptest.NewServer(Handler(svc, func(*http.Request) string { return "https://cms.example.com" }))
	t.Cleanup(srv.Close)
	f := &fixture{t: t, svc: svc, admin: admin, srv: srv}
	if _, err := svc.CreateSite(ctx, admin, control.NewSite{Name: "Blog", Languages: []string{"en", "de"}}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []control.NewContentType{
		{Key: "person", Name: "Person", Schema: []byte(`{"fields": [{"key": "name", "kind": "text"}]}`)},
		{Key: "post", Name: "Post", Description: "Articles of the blog", Schema: []byte(`{"fields": [
		  {"key": "title", "kind": "text", "translatable": true},
		  {"key": "date", "kind": "date"},
		  {"key": "tags", "kind": "list"},
		  {"key": "author", "kind": "reference", "label": "Written by"},
		  {"key": "body", "kind": "markdown", "translatable": true},
		  {"key": "parts", "kind": "blocks", "allowed_blocks": ["quote"]}],
		  "blocks": [{"key": "quote", "label": "Quote", "fields": [{"key": "text", "kind": "markdown"}, {"key": "who", "kind": "text"}]}]}`)},
	} {
		if _, err := svc.CreateContentType(ctx, admin, "blog", n); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *fixture) entry(typ, values string, publish bool) control.Entry {
	f.t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(values), &v); err != nil {
		f.t.Fatal(err)
	}
	e, err := f.svc.CreateEntry(context.Background(), f.admin, "blog", typ, control.NewEntry{Values: v, Publish: publish})
	if err != nil {
		f.t.Fatal(err)
	}
	return e
}

func (f *fixture) get(path string, header map[string]string) (*http.Response, string) {
	f.t.Helper()
	req, _ := http.NewRequest("GET", f.srv.URL+path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func TestReadAPI(t *testing.T) {
	f := newFixture(t)
	ada := f.entry("person", `{"name": "Ada [the first]"}`, true)
	f.entry("post", `{"title": {"en": "Hello", "de": "Hallo"}, "date": "2026-12-04", "tags": ["go", "cms"], "author": "`+ada.ID+`",
	  "body": {"en": "Some *text*.\n", "de": "Etwas *Text*."},
	  "parts": [{"type": "quote", "fields": {"text": "Less is more.", "who": "Mies"}}]}`, true)
	f.entry("post", `{"title": {"en": "Secret"}}`, false)

	// The site with its content types.
	res, body := f.get("/content/blog", nil)
	if res.StatusCode != 200 || !strings.Contains(body, `"key":"post"`) || !strings.Contains(body, `"default_language":"en"`) {
		t.Fatalf("index: %d %s", res.StatusCode, body)
	}

	// A list with an ETag that answers 304 while it matches.
	res, body = f.get("/content/blog/post?filter.tags=go&lang=de&resolve=author", nil)
	etag := res.Header.Get("ETag")
	if res.StatusCode != 200 || etag == "" || res.Header.Get("Cache-Control") != "public, max-age=60" ||
		res.Header.Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(body, `"title":"Hallo"`) ||
		!strings.Contains(body, `"name":"Ada [the first]"`) || strings.Contains(body, "Secret") || !strings.Contains(body, `"total":1`) {
		t.Fatalf("list: %d %v %s", res.StatusCode, res.Header, body)
	}
	if res, _ := f.get("/content/blog/post?filter.tags=go&lang=de&resolve=author", map[string]string{"If-None-Match": etag}); res.StatusCode != 304 {
		t.Fatalf("unchanged list: %d", res.StatusCode)
	}

	// Mistakes are named.
	for path, want := range map[string]string{
		"/content/blog/post?limt=5":          `there is no parameter \"limt\" here`,
		"/content/blog/post?limit=x":         "limit must be a whole number",
		"/content/blog/post?filter.body=x":   `field \"body\" cannot be filtered by`,
		"/content/blog/post/hello?sort=slug": `there is no parameter \"sort\" here`,
		"/content/blog/post/secret":          "entry not found",
		"/content/blog/nope":                 `no content type \"nope\"`,
		"/content/nope/post":                 "site not found",
		"/content/blog/post/hello/more":      "nothing here",
	} {
		if res, body := f.get(path, nil); res.StatusCode < 400 || !strings.Contains(strings.ToLower(body), strings.ToLower(want)) {
			t.Errorf("%s: %d %s", path, res.StatusCode, body)
		}
	}
	if res, _ := f.get("/content/blog", map[string]string{"Authorization": "Basic x"}); res.StatusCode != 401 || res.Header.Get("WWW-Authenticate") == "" {
		t.Errorf("a header that is no bearer key: %d", res.StatusCode)
	}
	req, _ := http.NewRequest("POST", f.srv.URL+"/content/blog/post", nil)
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 405 {
		t.Errorf("POST: %v %v", res, err)
	}
	req, _ = http.NewRequest("OPTIONS", f.srv.URL+"/content/blog/post", nil)
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 204 || !strings.Contains(res.Header.Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Errorf("preflight: %v %v", res, err)
	}

	// Markdown, by its address or by asking for it.
	res, md := f.get("/content/blog/post/hello.md", nil)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/markdown; charset=utf-8" || res.Header.Get("Content-Language") != "en" {
		t.Fatalf("markdown: %d %v %s", res.StatusCode, res.Header, md)
	}
	for _, part := range []string{
		"---\ntype: \"post\"\nslug: \"hello\"\nlanguage: \"en\"\npublished_at: ",
		"title: \"Hello\"\ndate: \"2026-12-04\"\ntags: [\"go\",\"cms\"]\n---\n\n# Hello\n",
		"## Written by\n\n- [Ada \\[the first\\]](https://cms.example.com/content/blog/person/ada-the-first.md)\n",
		"## Body\n\nSome *text*.\n\n## Parts\n\n### Quote\n\nLess is more.\n\n- Who: Mies\n",
	} {
		if !strings.Contains(md, part) {
			t.Errorf("markdown lacks %q:\n%s", part, md)
		}
	}
	if _, de := f.get("/content/blog/post/hello", map[string]string{"Accept": "text/markdown"}); !strings.Contains(de, "# Hello") {
		t.Errorf("markdown by Accept: %s", de)
	}
	if _, de := f.get("/content/blog/post/hello.md?lang=de", nil); !strings.Contains(de, "# Hallo\n") || !strings.Contains(de, "Etwas *Text*.") {
		t.Errorf("markdown in German: %s", de)
	}

	// llms.txt lists what is published, linked to its Markdown.
	res, llms := f.get("/content/blog/llms.txt", nil)
	if res.StatusCode != 200 || !strings.HasPrefix(llms, "# Blog\n\n> The content of Blog.") ||
		!strings.Contains(llms, "## Post\n\nArticles of the blog\n\n- [Hello](https://cms.example.com/content/blog/post/hello.md)\n") ||
		strings.Contains(llms, "Secret") || !strings.Contains(llms, "Languages: en, de (default en)") {
		t.Fatalf("llms.txt: %d\n%s", res.StatusCode, llms)
	}
}

func TestReadAPIKeys(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.entry("post", `{"title": {"en": "Draft"}}`, false)
	private := false
	if _, err := f.svc.UpdateSite(ctx, f.admin, "blog", control.SiteChange{Public: &private}); err != nil {
		t.Fatal(err)
	}
	if res, body := f.get("/content/blog/llms.txt", nil); res.StatusCode != 401 || !strings.Contains(body, "can only be read with a key") {
		t.Fatalf("no key: %d %s", res.StatusCode, body)
	}
	read, _ := f.svc.CreateContentKey(ctx, f.admin, "blog", "Website", control.KeyRead)
	res, body := f.get("/content/blog/post", map[string]string{"Authorization": "Bearer " + read.Secret})
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "private, max-age=60" || !strings.Contains(body, `"total":0`) {
		t.Fatalf("read key: %d %v %s", res.StatusCode, res.Header, body)
	}
	preview, _ := f.svc.CreateContentKey(ctx, f.admin, "blog", "Preview", control.KeyPreview)
	res, body = f.get("/content/blog/post/draft.md", map[string]string{"Authorization": "Bearer " + preview.Secret})
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("ETag") != "" || !strings.Contains(body, "status: \"draft\"") {
		t.Fatalf("preview: %d %v %s", res.StatusCode, res.Header, body)
	}
	if _, llms := f.get("/content/blog/llms.txt", map[string]string{"Authorization": "Bearer " + preview.Secret}); !strings.Contains(llms, "This is a preview") || !strings.Contains(llms, "[Draft]") {
		t.Fatalf("preview llms.txt: %s", llms)
	}
}

func TestReadAPIMedia(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><script>alert(1)</script></svg>`
	m, err := f.svc.UploadMedium(ctx, f.admin, "blog", control.NewMedium{Name: "logo.svg", Body: strings.NewReader(svg), Alt: map[string]string{"en": "Our [logo]"}})
	if err != nil {
		t.Fatal(err)
	}
	path := "/content/blog/media/" + m.ID + "/logo.svg"
	res, body := f.get(path, nil)
	if res.StatusCode != 200 || body != svg || res.Header.Get("Content-Type") != "image/svg+xml" ||
		!strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") || res.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" ||
		res.Header.Get("Content-Disposition") != `inline; filename=logo.svg` {
		t.Fatalf("medium: %d %v %q", res.StatusCode, res.Header, body)
	}
	if res, body := f.get(path, map[string]string{"Range": "bytes=5-8"}); res.StatusCode != 206 || body != svg[5:9] {
		t.Fatalf("range: %d %q", res.StatusCode, body)
	}
	if res, _ := f.get(path, map[string]string{"If-None-Match": res.Header.Get("ETag")}); res.StatusCode != 304 {
		t.Fatalf("unchanged medium: %d", res.StatusCode)
	}
	if res, _ := f.get("/content/blog/media/nope", nil); res.StatusCode != 404 {
		t.Fatalf("unknown medium: %d", res.StatusCode)
	}

	// In an entry: an object in JSON, an image in Markdown.
	pt, _ := f.svc.ContentType(ctx, f.admin, "blog", "person")
	pt.Schema.Fields = append(pt.Schema.Fields, schema.Field{Key: "photo", Kind: schema.Medium})
	sc, _ := json.Marshal(pt.Schema)
	if _, err := f.svc.UpdateContentType(ctx, f.admin, "blog", "person", control.ContentTypeChange{Schema: sc}); err != nil {
		t.Fatal(err)
	}
	f.entry("person", `{"name": "Ada", "photo": "`+m.ID+`"}`, true)
	if _, body := f.get("/content/blog/person/ada?lang=en", nil); !strings.Contains(body, `"url":"https://cms.example.com`+path+`"`) || !strings.Contains(body, `"alt":"Our [logo]"`) {
		t.Fatalf("medium in JSON: %s", body)
	}
	if _, md := f.get("/content/blog/person/ada.md", nil); !strings.Contains(md, "![Our \\[logo\\]](https://cms.example.com"+path+")") {
		t.Fatalf("medium in Markdown: %s", md)
	}
}

func TestReadAPIVariants(t *testing.T) {
	f := newFixture(t)
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 800, 400)))
	m, err := f.svc.UploadMedium(context.Background(), f.admin, "blog", control.NewMedium{Name: "wide.png", Body: &b})
	if err != nil {
		t.Fatal(err)
	}
	path := "/content/blog/media/" + m.ID + "/wide.png"
	res, body := f.get(path+"?w=320&format=webp", nil)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/webp" || res.Header.Get("ETag") != `"`+m.Hash+`-w320.webp"` ||
		res.Header.Get("Content-Disposition") != "inline; filename=wide.webp" || len(body) == 0 || res.Header.Get("Vary") != "Authorization" {
		t.Fatalf("variant: %d %v", res.StatusCode, res.Header)
	}
	res, _ = f.get(path+"?w=640", map[string]string{"Accept": "image/webp,*/*"})
	if res.Header.Get("Content-Type") != "image/webp" || !strings.Contains(strings.Join(res.Header.Values("Vary"), ","), "Accept") {
		t.Fatalf("auto: %v", res.Header)
	}
	for q, want := range map[string]string{"?w=100": "the width must be one of", "?w=x": "w must be a width", "?format=bmp": "the format must be", "?size=2": `no parameter \"size\"`} {
		if res, body := f.get(path+q, nil); res.StatusCode != 400 || !strings.Contains(strings.ToLower(body), strings.ToLower(want)) {
			t.Errorf("%s: %d %s", q, res.StatusCode, body)
		}
	}
}
