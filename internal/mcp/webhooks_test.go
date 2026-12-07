package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ownlabs-dev/owncms/internal/control"
)

func TestWebhookTools(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.CreateSite(ctx, f.admin, control.NewSite{Name: "Blog"}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	recv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		calls.Add(1)
		w.Write([]byte("thanks"))
	}))
	defer recv.Close()
	write := f.token("write")

	got := f.call(write, callTool("create_webhook", `{"site": "blog", "name": "Rebuild", "url": "`+recv.URL+`/hook", "events": ["entry.publish", "entry.delete"]}`))
	if strings.Contains(got, `"isError":true`) || !strings.Contains(got, `ocmw_`) {
		t.Fatalf("create_webhook: %s", got)
	}
	var res struct {
		Result struct {
			Structured struct {
				ID string `json:"id"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got), &res); err != nil || res.Result.Structured.ID == "" {
		t.Fatalf("no id: %s", got)
	}
	id := res.Result.Structured.ID

	// The secret is never listed again.
	list := f.call(write, callTool("list_webhooks", `{"site": "blog"}`))
	if !strings.Contains(list, `"name":"Rebuild"`) || strings.Contains(list, "ocmw_") {
		t.Fatalf("list_webhooks: %s", list)
	}
	test := f.call(write, callTool("test_webhook", `{"site": "blog", "id": "`+id+`"}`))
	if !strings.Contains(test, `"state":"delivered"`) || !strings.Contains(test, `"response":"thanks"`) || calls.Load() != 1 {
		t.Fatalf("test_webhook: %s", test)
	}
	deliveries := f.call(write, callTool("list_webhook_deliveries", `{"site": "blog", "id": "`+id+`"}`))
	var dl struct {
		Result struct {
			Structured struct {
				Deliveries []struct {
					ID string `json:"id"`
				} `json:"deliveries"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	json.Unmarshal([]byte(deliveries), &dl)
	if len(dl.Result.Structured.Deliveries) != 1 {
		t.Fatalf("list_webhook_deliveries: %s", deliveries)
	}
	again := f.call(write, callTool("redeliver_webhook", `{"site": "blog", "id": "`+id+`", "delivery": "`+dl.Result.Structured.Deliveries[0].ID+`"}`))
	if !strings.Contains(again, `"state":"delivered"`) || calls.Load() != 2 {
		t.Fatalf("redeliver_webhook: %s", again)
	}
	upd := f.call(write, callTool("update_webhook", `{"site": "blog", "id": "`+id+`", "enabled": false}`))
	if !strings.Contains(upd, `"enabled":false`) {
		t.Fatalf("update_webhook: %s", upd)
	}
	// A read token lists but does not add.
	read := f.token("read")
	if got := f.call(read, callTool("create_webhook", `{"site": "blog", "name": "X", "url": "https://example.com/", "events": ["entry.publish"]}`)); !strings.Contains(got, `"isError":true`) || !strings.Contains(got, "can only read") {
		t.Fatalf("read token made a webhook: %s", got)
	}
	if got := f.call(write, callTool("delete_webhook", `{"site": "blog", "id": "`+id+`"}`)); strings.Contains(got, `"isError":true`) {
		t.Fatalf("delete_webhook: %s", got)
	}
}
