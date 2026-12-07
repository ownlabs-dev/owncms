package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/owncms/internal/api"
	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
	"github.com/ownlabs-dev/owncms/internal/webui"
)

// TestWebhooksHTTP manages a site's webhooks through the API, signed in
// with the session cookie, and sends to a receiver.
func TestWebhooksHTTP(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		box, err := panzerschrank.New(panzerschrank.GenerateKey())
		if err != nil {
			t.Fatal(err)
		}
		svc, err := control.New(ctx, control.Config{Store: st, Secrets: box, Version: "test", WebhooksAllowPrivate: true})
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(handler(&api.Server{Control: svc}, svc, webui.Handler(nil), ""))
		defer srv.Close()
		var calls atomic.Int32
		var lastSig atomic.Value
		recv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			lastSig.Store(r.Header.Get(control.HeaderSignature))
			calls.Add(1)
			w.WriteHeader(http.StatusAccepted)
		}))
		defer recv.Close()

		jar, _ := cookiejar.New(nil)
		browser := &http.Client{Jar: jar}
		do := func(method, path, body string) (int, string) {
			t.Helper()
			req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
			req.Header.Set(api.CSRFHeader, "1")
			res, err := browser.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			return res.StatusCode, string(b)
		}
		setup, _ := json.Marshal(map[string]string{"code": svc.SetupCode(), "email": "ada@example.com", "password": "correct horse battery"})
		if code, body := do("POST", "/api/setup", string(setup)); code != 201 {
			t.Fatalf("setup: %d %s", code, body)
		}
		if code, body := do("POST", "/api/sites", `{"name": "Blog"}`); code != 201 {
			t.Fatalf("site: %d %s", code, body)
		}

		code, body := do("POST", "/api/sites/blog/webhooks", `{"name": "Rebuild", "url": "`+recv.URL+`", "events": ["entry.publish"]}`)
		if code != 201 || !strings.Contains(body, `"secret":"ocmw_`) {
			t.Fatalf("create: %d %s", code, body)
		}
		var hook struct {
			ID      string `json:"id"`
			Secret  string `json:"secret"`
			Version int64  `json:"version"`
		}
		json.Unmarshal([]byte(body), &hook)
		if code, body := do("POST", "/api/sites/blog/webhooks", `{"name": "Bad", "url": "ftp://example.com", "events": ["entry.publish"]}`); code != 400 || !strings.Contains(body, "https") {
			t.Fatalf("bad address: %d %s", code, body)
		}
		if code, body := do("GET", "/api/sites/blog/webhooks", ""); code != 200 || !strings.Contains(body, `"name":"Rebuild"`) || strings.Contains(body, hook.Secret) {
			t.Fatalf("list: %d %s", code, body)
		}
		code, body = do("POST", "/api/sites/blog/webhooks/"+hook.ID+"/test", "")
		if code != 200 || !strings.Contains(body, `"state":"delivered"`) || !strings.Contains(body, `"status_code":202`) || calls.Load() != 1 {
			t.Fatalf("test: %d %s", code, body)
		}
		var d struct {
			ID string `json:"id"`
		}
		json.Unmarshal([]byte(body), &d)
		if code, body := do("GET", "/api/sites/blog/webhooks/"+hook.ID+"/deliveries", ""); code != 200 || !strings.Contains(body, d.ID) {
			t.Fatalf("deliveries: %d %s", code, body)
		}
		if code, body := do("GET", "/api/sites/blog/webhooks/"+hook.ID+"/deliveries/"+d.ID, ""); code != 200 || !strings.Contains(body, `"payload":{"id":`) {
			t.Fatalf("delivery: %d %s", code, body)
		}
		if code, body := do("POST", "/api/sites/blog/webhooks/"+hook.ID+"/deliveries/"+d.ID+"/redeliver", ""); code != 200 || calls.Load() != 2 {
			t.Fatalf("redeliver: %d %s", code, body)
		}
		code, body = do("POST", "/api/sites/blog/webhooks/"+hook.ID+"/secret", "")
		if code != 200 || !strings.Contains(body, `"secret":"ocmw_`) || strings.Contains(body, hook.Secret) {
			t.Fatalf("rotate: %d %s", code, body)
		}
		if code, body := do("PATCH", "/api/sites/blog/webhooks/"+hook.ID, `{"version": 1, "enabled": false}`); code != 409 {
			t.Fatalf("stale change: %d %s", code, body)
		}
		if code, body := do("PATCH", "/api/sites/blog/webhooks/"+hook.ID, `{"enabled": false, "name": "Rebuild later"}`); code != 200 || !strings.Contains(body, `"enabled":false`) {
			t.Fatalf("change: %d %s", code, body)
		}
		if code, body := do("DELETE", "/api/sites/blog/webhooks/"+hook.ID, ""); code != 204 {
			t.Fatalf("delete: %d %s", code, body)
		}
		if code, _ := do("GET", "/api/sites/blog/webhooks/"+hook.ID, ""); code != 404 {
			t.Fatalf("after delete: %d", code)
		}
		if code, body := do("GET", "/api/activity", ""); code != 200 || !strings.Contains(body, "webhook.redeliver") || strings.Contains(body, "ocmw_") {
			t.Fatalf("activity: %d %s", code, body)
		}
	})
}
