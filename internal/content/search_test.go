package content

import (
	"context"
	"strings"
	"testing"

	"github.com/ownlabs-dev/owncms/internal/control"
)

func TestReadAPISearch(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.entry("post", `{"title": {"en": "Lighthouses", "de": "Leuchttürme"}, "body": {"en": "Keepers of the *coast*."},
	  "parts": [{"type": "quote", "fields": {"text": "The sea is wide.", "who": "Ahab"}}]}`, true)
	f.entry("post", `{"title": {"en": "Secret coast"}}`, false)

	res, body := f.get("/content/blog/search?q=coast", nil)
	etag := res.Header.Get("ETag")
	if res.StatusCode != 200 || etag == "" || res.Header.Get("Cache-Control") != "public, max-age=60" ||
		!strings.Contains(body, `"slug":"lighthouses"`) || !strings.Contains(body, `"snippet":"Keepers of the coast. The sea is wide. Ahab"`) ||
		strings.Contains(body, "Secret") || !strings.Contains(body, `"total":1`) || strings.Contains(body, `"status"`) {
		t.Fatalf("search: %d %v %s", res.StatusCode, res.Header, body)
	}
	if res, _ := f.get("/content/blog/search?q=coast", map[string]string{"If-None-Match": etag}); res.StatusCode != 304 {
		t.Fatalf("unchanged search: %d", res.StatusCode)
	}
	if _, body := f.get("/content/blog/search?q=leucht&lang=de&type=post&limit=5&offset=0", nil); !strings.Contains(body, `"title":"Leuchttürme"`) ||
		!strings.Contains(body, `"language":"de"`) {
		t.Fatalf("in German: %s", body)
	}
	for path, want := range map[string]string{
		"/content/blog/search":                               "the search text is empty",
		"/content/blog/search?q=x&sort=slug":                 `there is no parameter \"sort\" here`,
		"/content/blog/search?q=x&limit=-1":                  "limit must be a whole number",
		"/content/blog/search?q=x&type=nope":                 `no content type \"nope\"`,
		"/content/blog/search?q=x&lang=fr":                   `the site has no language \"fr\"`,
		"/content/nope/search?q=x":                           "site not found",
		"/content/blog/search?q=" + strings.Repeat("a", 201): "at most 200 characters",
	} {
		if res, body := f.get(path, nil); res.StatusCode < 400 || res.StatusCode >= 500 || !strings.Contains(strings.ToLower(body), strings.ToLower(want)) {
			t.Errorf("%s: %d %s", path, res.StatusCode, body)
		}
	}
	// Signs of query languages are text, never an error of the server.
	for _, q := range []string{`%22`, `NEAR(a%20b)`, `a%3Ab`, `*`, `a%26b`, `a%7Cb`, `!a`, `%27)%3B--`, `a:*`} {
		if res, body := f.get("/content/blog/search?q="+q, nil); res.StatusCode != 200 {
			t.Errorf("%s: %d %s", q, res.StatusCode, body)
		}
	}

	// A preview key finds drafts, and the answer is not kept.
	preview, _ := f.svc.CreateContentKey(ctx, f.admin, "blog", "Preview", control.KeyPreview)
	res, body = f.get("/content/blog/search?q=secret", map[string]string{"Authorization": "Bearer " + preview.Secret})
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" || !strings.Contains(body, `"slug":"secret-coast"`) ||
		!strings.Contains(body, `"status":"draft"`) || !strings.Contains(body, `"preview":true`) {
		t.Fatalf("preview: %d %v %s", res.StatusCode, res.Header, body)
	}
	private := false
	if _, err := f.svc.UpdateSite(ctx, f.admin, "blog", control.SiteChange{Public: &private}); err != nil {
		t.Fatal(err)
	}
	if res, _ := f.get("/content/blog/search?q=coast", nil); res.StatusCode != 401 {
		t.Fatalf("not public: %d", res.StatusCode)
	}
	read, _ := f.svc.CreateContentKey(ctx, f.admin, "blog", "Website", control.KeyRead)
	res, body = f.get("/content/blog/search?q=coast", map[string]string{"Authorization": "Bearer " + read.Secret})
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "private, max-age=60" || strings.Contains(body, "Secret") {
		t.Fatalf("read key: %d %v %s", res.StatusCode, res.Header, body)
	}
}
