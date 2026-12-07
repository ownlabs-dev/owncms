package control

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

// receiver is a webhook receiver for tests: it keeps what it got and
// answers status.
type receiver struct {
	mu     sync.Mutex
	got    []received
	status int
	srv    *httptest.Server
}

type received struct {
	header http.Header
	body   []byte
}

func newReceiver(t *testing.T) *receiver {
	r := &receiver{status: http.StatusNoContent}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.got = append(r.got, received{req.Header.Clone(), b})
		w.WriteHeader(r.status)
		if r.status >= 300 {
			io.WriteString(w, "something broke here")
		}
	}))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *receiver) answer(status int) {
	r.mu.Lock()
	r.status = status
	r.mu.Unlock()
}

// take returns what came since the last call.
func (r *receiver) take() []received {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.got
	r.got = nil
	return out
}

// verify checks a signature as a receiver would.
func verify(t *testing.T, secret string, got received) payload {
	t.Helper()
	var ts, v1 string
	for _, part := range strings.Split(got.header.Get(HeaderSignature), ",") {
		k, v, _ := strings.Cut(part, "=")
		switch k {
		case "t":
			ts = v
		case "v1":
			v1 = v
		}
	}
	if _, err := strconv.ParseInt(ts, 10, 64); err != nil {
		t.Fatalf("no time in the signature %q", got.header.Get(HeaderSignature))
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "." + string(got.body)))
	want := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(v1)) {
		t.Fatalf("signature %q does not verify", got.header.Get(HeaderSignature))
	}
	var p payload
	if err := json.Unmarshal(got.body, &p); err != nil {
		t.Fatal(err)
	}
	if got.header.Get(HeaderEvent) != p.Event || got.header.Get(HeaderDelivery) == "" || got.header.Get("Content-Type") != "application/json" {
		t.Fatalf("headers %v", got.header)
	}
	return p
}

// hookSetup gives the service a secret key, a clock that only moves when
// told, and allows the loopback receiver.
func hookSetup(t *testing.T, svc *Service, st *store.Store) *time.Time {
	t.Helper()
	box, err := panzerschrank.New(panzerschrank.GenerateKey())
	if err != nil {
		t.Fatal(err)
	}
	svc.secrets = box
	svc.hooks.private = true
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	st.Now = svc.now
	return &now
}

func TestWebhookDeliveries(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)
		now := hookSetup(t, svc, st)
		rec := newReceiver(t)

		hook, err := svc.CreateWebhook(ctx, admin, "blog", NewWebhook{Name: "Rebuild", URL: rec.srv.URL + "/build?x=1",
			Events: []string{EventDelete, EventPublish, EventUnpublish}, Types: []string{"post"}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(hook.Secret, WebhookSecretPrefix) || !hook.Enabled || strings.Join(hook.Events, ",") != "entry.publish,entry.unpublish,entry.delete" {
			t.Fatalf("created %+v", hook)
		}
		// The secret is sealed in the database, never kept as it is.
		rows, err := st.Webhooks(ctx, mustSite(t, svc, admin, "blog"))
		if err != nil || len(rows) != 1 || rows[0].Secret == "" || strings.Contains(rows[0].Secret, hook.Secret) || strings.Contains(rows[0].Secret, hook.Secret[len(WebhookSecretPrefix):]) {
			t.Fatalf("stored %+v %v", rows, err)
		}
		// One only for people: posts do not reach it.
		people, err := svc.CreateWebhook(ctx, admin, "blog", NewWebhook{Name: "People", URL: rec.srv.URL + "/people", Events: []string{EventPublish}, Types: []string{"person"}})
		if err != nil {
			t.Fatal(err)
		}

		// Publish: one signed delivery with the entry.
		e, err := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"title": {"de": "Hallo", "en": "Hello"}}`), Publish: true})
		if err != nil {
			t.Fatal(err)
		}
		svc.deliverDue(ctx)
		got := rec.take()
		if len(got) != 1 {
			t.Fatalf("%d deliveries after publishing", len(got))
		}
		p := verify(t, hook.Secret, got[0])
		if p.Event != EventPublish || p.Site != "blog" || p.Entry == nil || p.Entry.ID != e.ID || p.Entry.Type != "post" ||
			p.Entry.Slug != "hallo" || p.Entry.Title != "Hallo" || p.Entry.PublishedAt == nil || p.ID == "" || !p.At.Equal(*now) {
			t.Fatalf("payload %s", got[0].body)
		}
		if strings.Contains(string(got[0].body), "values") {
			t.Fatalf("the payload carries the entry's values: %s", got[0].body)
		}

		// Unpublish is wanted, archive is not; delete is.
		if _, err := svc.UnpublishEntry(ctx, admin, "blog", e.ID, 0, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ArchiveEntry(ctx, admin, "blog", e.ID, true, 0, ""); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteEntry(ctx, admin, "blog", e.ID, ""); err != nil {
			t.Fatal(err)
		}
		svc.deliverDue(ctx)
		got = rec.take()
		if len(got) != 2 || verify(t, hook.Secret, got[0]).Event != EventUnpublish || verify(t, hook.Secret, got[1]).Event != EventDelete {
			t.Fatalf("deliveries %d", len(got))
		}
		// A person reaches the other webhook only.
		if _, err := svc.CreateEntry(ctx, admin, "blog", "person", NewEntry{Values: vals(t, `{"name": "Ada"}`), Publish: true}); err != nil {
			t.Fatal(err)
		}
		svc.deliverDue(ctx)
		if got = rec.take(); len(got) != 1 || verify(t, people.Secret, got[0]).Entry.Type != "person" {
			t.Fatalf("person deliveries %d", len(got))
		}

		// A failing receiver: retried after 1 min, 5 min, 30 min, 2 h, 12 h, then given up.
		rec.answer(http.StatusInternalServerError)
		e2, err := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"title": {"de": "Zweiter", "en": "Second"}}`), Publish: true})
		if err != nil {
			t.Fatal(err)
		}
		svc.deliverDue(ctx)
		if len(rec.take()) != 1 {
			t.Fatal("no first attempt")
		}
		list, err := svc.WebhookDeliveries(ctx, admin, "blog", hook.ID, 0)
		if err != nil {
			t.Fatal(err)
		}
		d := list[0]
		if d.State != store.DeliveryPending || d.Attempts != 1 || d.StatusCode != 500 || d.Response != "something broke here" ||
			d.NextAt == nil || !d.NextAt.Equal(now.Add(time.Minute)) || d.Error == "" {
			t.Fatalf("after a failure %+v", d)
		}
		svc.deliverDue(ctx)
		if len(rec.take()) != 0 {
			t.Fatal("retried before the pause")
		}
		for i, pause := range webhookRetries {
			*now = now.Add(pause)
			svc.deliverDue(ctx)
			if n := len(rec.take()); n != 1 {
				t.Fatalf("retry %d: %d attempts", i+1, n)
			}
		}
		*now = now.Add(48 * time.Hour)
		svc.deliverDue(ctx)
		if len(rec.take()) != 0 {
			t.Fatal("sent after giving up")
		}
		list, _ = svc.WebhookDeliveries(ctx, admin, "blog", hook.ID, 0)
		if d = list[0]; d.State != store.DeliveryFailed || d.Attempts != 6 || d.NextAt != nil {
			t.Fatalf("given up %+v", d)
		}

		// Sent again by hand: a new delivery with the same body, at once.
		rec.answer(http.StatusOK)
		again, err := svc.RedeliverWebhook(ctx, admin, "blog", hook.ID, d.ID)
		if err != nil || again.State != store.DeliveryDelivered || again.EventID != d.EventID || again.ID == d.ID || again.StatusCode != 200 {
			t.Fatalf("redelivered %+v %v", again, err)
		}
		got = rec.take()
		if len(got) != 1 || verify(t, hook.Secret, got[0]).Entry.ID != e2.ID {
			t.Fatalf("redelivery %d", len(got))
		}
		one, err := svc.WebhookDelivery(ctx, admin, "blog", hook.ID, again.ID)
		if err != nil || !strings.Contains(string(one.Payload), e2.ID) {
			t.Fatalf("one delivery %+v %v", one, err)
		}

		// A test event, also to a webhook that is turned off; nothing else goes there.
		off := false
		if _, err := svc.UpdateWebhook(ctx, admin, "blog", hook.ID, WebhookChange{Enabled: &off}); err != nil {
			t.Fatal(err)
		}
		test, err := svc.TestWebhook(ctx, admin, "blog", hook.ID)
		if err != nil || test.State != store.DeliveryDelivered || test.Event != EventTest {
			t.Fatalf("test %+v %v", test, err)
		}
		if got = rec.take(); len(got) != 1 || verify(t, hook.Secret, got[0]).Entry != nil {
			t.Fatal("test event")
		}
		if _, err := svc.PublishEntry(ctx, admin, "blog", e2.ID, 0, ""); err != nil {
			t.Fatal(err)
		}
		svc.deliverDue(ctx)
		if len(rec.take()) != 0 {
			t.Fatal("sent to a webhook that is turned off")
		}

		// Sent again by hand while it waits for a retry: the waiting one stops.
		on := true
		if _, err := svc.UpdateWebhook(ctx, admin, "blog", hook.ID, WebhookChange{Enabled: &on}); err != nil {
			t.Fatal(err)
		}
		rec.answer(http.StatusBadGateway)
		if _, err := svc.UnpublishEntry(ctx, admin, "blog", e2.ID, 0, ""); err != nil {
			t.Fatal(err)
		}
		svc.deliverDue(ctx)
		rec.take()
		list, _ = svc.WebhookDeliveries(ctx, admin, "blog", hook.ID, 0)
		waiting := list[0]
		if waiting.State != store.DeliveryPending || waiting.Event != EventUnpublish {
			t.Fatalf("waiting %+v", waiting)
		}
		rec.answer(http.StatusOK)
		if again, err := svc.RedeliverWebhook(ctx, admin, "blog", hook.ID, waiting.ID); err != nil || again.State != store.DeliveryDelivered {
			t.Fatalf("sent again %+v %v", again, err)
		}
		*now = now.Add(time.Hour)
		svc.deliverDue(ctx)
		if got = rec.take(); len(got) != 1 {
			t.Fatalf("%d requests: the waiting delivery was retried as well", len(got))
		}
		if d, _ := svc.WebhookDelivery(ctx, admin, "blog", hook.ID, waiting.ID); d.State != store.DeliveryFailed || d.NextAt != nil {
			t.Fatalf("the waiting one %+v", d)
		}

		// A new secret: the old one no longer verifies.
		rotated, err := svc.RotateWebhookSecret(ctx, admin, "blog", hook.ID)
		if err != nil || rotated.Secret == hook.Secret || !strings.HasPrefix(rotated.Secret, WebhookSecretPrefix) {
			t.Fatalf("rotated %v", err)
		}
		if _, err := svc.TestWebhook(ctx, admin, "blog", hook.ID); err != nil {
			t.Fatal(err)
		}
		verify(t, rotated.Secret, rec.take()[0])

		// Only the newest deliveries are kept.
		for range store.KeepDeliveries + 3 {
			if _, err := svc.TestWebhook(ctx, admin, "blog", people.ID); err != nil {
				t.Fatal(err)
			}
		}
		rec.take()
		if list, _ = svc.WebhookDeliveries(ctx, admin, "blog", people.ID, 500); len(list) != store.KeepDeliveries {
			t.Fatalf("%d deliveries kept", len(list))
		}

		// The activity log names the webhook, never its secret or whole address.
		acts, _ := svc.Activities(ctx, admin, 100)
		for _, a := range acts {
			if strings.Contains(a.Detail+a.Target, "ocmw_") || strings.Contains(a.Detail, "/build") {
				t.Fatalf("activity %+v", a)
			}
		}
		if acts[0].Action != "webhook.test" {
			t.Fatalf("newest activity %+v", acts[0])
		}

		// Deleting the site removes its webhooks and their deliveries.
		if err := svc.DeleteSite(ctx, admin, "blog", "Blog"); err != nil {
			t.Fatal(err)
		}
		if m, err := st.WebhooksByID(ctx, []string{hook.ID, people.ID}); err != nil || len(m) != 0 {
			t.Fatalf("after deleting the site %v %v", m, err)
		}
		if ds, _ := st.Deliveries(ctx, hook.ID, 10); len(ds) != 0 {
			t.Fatalf("deliveries left %d", len(ds))
		}
	})
}

func mustSite(t *testing.T, svc *Service, a Actor, ref string) string {
	t.Helper()
	s, err := svc.Site(context.Background(), a, ref)
	if err != nil {
		t.Fatal(err)
	}
	return s.ID
}

func TestWebhookAddresses(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)
		hookSetup(t, svc, st)
		rec := newReceiver(t)
		ev := []string{EventPublish}
		hook, err := svc.CreateWebhook(ctx, admin, "blog", NewWebhook{Name: "Local", URL: rec.srv.URL, Events: ev})
		if err != nil {
			t.Fatal(err)
		}

		// In production only https addresses on the public internet.
		svc.hooks.private = false
		for _, u := range []string{rec.srv.URL, "https://127.0.0.1/x", "https://localhost/x", "https://10.0.0.8/", "https://[::1]/",
			"https://169.254.169.254/latest", "ftp://example.com/", "https://user:pw@example.com/", "example.com", ""} {
			_, err := svc.CreateWebhook(ctx, admin, "blog", NewWebhook{Name: "X", URL: u, Events: ev})
			wantKind(t, err, Invalid)
		}
		if _, err := svc.CreateWebhook(ctx, admin, "blog", NewWebhook{Name: "X", URL: "https://example.com/hook", Events: ev}); err != nil {
			t.Fatal(err)
		}
		// One that names a private address (or a name that leads to one) is
		// refused when it is called.
		d, err := svc.TestWebhook(ctx, admin, "blog", hook.ID)
		if err != nil || d.State != store.DeliveryFailed || !strings.Contains(d.Error, "public internet") || len(rec.take()) != 0 {
			t.Fatalf("private address called: %+v %v", d, err)
		}

		// Events and content types are checked.
		_, err = svc.CreateWebhook(ctx, admin, "blog", NewWebhook{Name: "X", URL: "https://example.com/", Events: []string{"entry.update"}})
		wantKind(t, err, Invalid)
		_, err = svc.CreateWebhook(ctx, admin, "blog", NewWebhook{Name: "X", URL: "https://example.com/"})
		wantKind(t, err, Invalid)
		_, err = svc.CreateWebhook(ctx, admin, "blog", NewWebhook{Name: "X", URL: "https://example.com/", Events: ev, Types: []string{"nope"}})
		wantKind(t, err, Invalid)
		_, err = svc.UpdateWebhook(ctx, admin, "blog", hook.ID, WebhookChange{Version: 99, Name: ptrTo("Y")})
		wantKind(t, err, Conflict)
	})
}

func ptrTo[T any](v T) *T { return &v }

func TestWebhookPermissions(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)
		hookSetup(t, svc, st)
		shop, _ := svc.CreateSite(ctx, admin, NewSite{Name: "Shop"})
		blog := mustSite(t, svc, admin, "blog")
		n := NewWebhook{Name: "Rebuild", URL: "https://example.com/hook", Events: []string{EventPublish}}
		shopHook, err := svc.CreateWebhook(ctx, admin, "shop", n)
		if err != nil {
			t.Fatal(err)
		}

		// Editors neither see nor manage webhooks.
		editor := person(t, svc, "eddie@example.com", store.RoleEditor, nil)
		_, err = svc.Webhooks(ctx, editor, "blog")
		wantKind(t, err, Forbidden)
		_, err = svc.CreateWebhook(ctx, editor, "blog", n)
		wantKind(t, err, Forbidden)

		// An admin of the blog manages its webhooks; the shop's are not found.
		blogAdmin := person(t, svc, "bea@example.com", store.RoleAdmin, []string{blog})
		mine, err := svc.CreateWebhook(ctx, blogAdmin, "blog", n)
		if err != nil {
			t.Fatal(err)
		}
		_, err = svc.Webhooks(ctx, blogAdmin, shop.ID)
		wantKind(t, err, NotFound)
		wantKind(t, svc.DeleteWebhook(ctx, blogAdmin, "shop", shopHook.ID), NotFound)
		// A webhook of another site is not found under this one.
		wantKind(t, svc.DeleteWebhook(ctx, admin, "blog", shopHook.ID), NotFound)

		// A read token lists them but changes nothing; a write token may.
		ro, _ := svc.CreateToken(ctx, admin, "Reader", "read", 0)
		ra, _ := svc.TokenActor(ctx, ro.Secret)
		if list, err := svc.Webhooks(ctx, ra, "blog"); err != nil || len(list) != 1 {
			t.Fatalf("read token %v %v", list, err)
		}
		_, err = svc.CreateWebhook(ctx, ra, "blog", n)
		wantKind(t, err, Forbidden)
		_, err = svc.RotateWebhookSecret(ctx, ra, "blog", mine.ID)
		wantKind(t, err, Forbidden)
		_, err = svc.TestWebhook(ctx, ra, "blog", mine.ID)
		wantKind(t, err, Forbidden)
		wo, _ := svc.CreateToken(ctx, blogAdmin, "Claude", "write", 0)
		wa, _ := svc.TokenActor(ctx, wo.Secret)
		if err := svc.DeleteWebhook(ctx, wa, "blog", mine.ID); err != nil {
			t.Fatal(err)
		}

		// Without the secret key there are no webhooks.
		svc.secrets = nil
		_, err = svc.CreateWebhook(ctx, admin, "blog", n)
		wantKind(t, err, Unavailable)
	})
}

func TestWebhookHeaders(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)
		hookSetup(t, svc, st)
		rec := newReceiver(t)
		ev := []string{EventPublish}
		token := "Bearer 3|coolify-token-value"

		hook, err := svc.CreateWebhook(ctx, admin, "blog", NewWebhook{Name: "Deploy", URL: rec.srv.URL, Events: ev,
			Headers: []WebhookHeader{{Name: " authorization ", Value: token}, {Name: "x-api-key", Value: "k1"}}})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(hook.Headers, ",") != "Authorization,X-Api-Key" {
			t.Fatalf("headers %v", hook.Headers)
		}
		// Values are sealed and never shown or logged.
		rows, _ := st.Webhooks(ctx, mustSite(t, svc, admin, "blog"))
		if rows[0].Headers == "" || strings.Contains(rows[0].Headers, "coolify-token-value") {
			t.Fatalf("headers stored as %q", rows[0].Headers)
		}
		list, _ := svc.Webhooks(ctx, admin, "blog")
		b, _ := json.Marshal(list)
		if strings.Contains(string(b), "coolify-token-value") || !strings.Contains(string(b), `"headers":["Authorization","X-Api-Key"]`) {
			t.Fatalf("listed %s", b)
		}

		// They are sent with every delivery; OwnCMS's own headers stay.
		d, err := svc.TestWebhook(ctx, admin, "blog", hook.ID)
		if err != nil || d.State != store.DeliveryDelivered {
			t.Fatalf("test %+v %v", d, err)
		}
		got := rec.take()
		if len(got) != 1 || got[0].header.Get("Authorization") != token || got[0].header.Get("X-Api-Key") != "k1" ||
			got[0].header.Get("Content-Type") != "application/json" {
			t.Fatalf("sent %v", got)
		}
		verify(t, hook.Secret, got[0])

		// A change with an empty value keeps it; left-out headers go.
		hook2, err := svc.UpdateWebhook(ctx, admin, "blog", hook.ID, WebhookChange{Headers: &[]WebhookHeader{{Name: "Authorization"}}})
		if err != nil || strings.Join(hook2.Headers, ",") != "Authorization" {
			t.Fatalf("changed %+v %v", hook2, err)
		}
		svc.TestWebhook(ctx, admin, "blog", hook.ID)
		got = rec.take()
		if len(got) != 1 || got[0].header.Get("Authorization") != token || got[0].header.Get("X-Api-Key") != "" {
			t.Fatalf("sent after change %v", got)
		}
		// Rotating the secret keeps them.
		if _, err := svc.RotateWebhookSecret(ctx, admin, "blog", hook.ID); err != nil {
			t.Fatal(err)
		}
		hook2, err = svc.UpdateWebhook(ctx, admin, "blog", hook.ID, WebhookChange{Headers: &[]WebhookHeader{}})
		if err != nil || len(hook2.Headers) != 0 {
			t.Fatalf("removed %+v %v", hook2, err)
		}

		// Checked: names, values, OwnCMS's own headers, how many.
		for _, h := range [][]WebhookHeader{
			{{Name: "Bad Name", Value: "x"}},
			{{Name: "X-Key"}},
			{{Name: "X-Key", Value: "a\r\nInjected: yes"}},
			{{Name: "Content-Type", Value: "text/plain"}},
			{{Name: "Host", Value: "example.com"}},
			{{Name: "X-Owncms-Signature", Value: "forged"}},
			{{Name: "X-Key", Value: "a"}, {Name: "x-key", Value: "b"}},
			{{Name: "X-Key", Value: strings.Repeat("a", maxHeaderValue+1)}},
			make([]WebhookHeader, maxWebhookHeaders+1),
		} {
			_, err := svc.CreateWebhook(ctx, admin, "blog", NewWebhook{Name: "X", URL: rec.srv.URL, Events: ev, Headers: h})
			wantKind(t, err, Invalid)
			if err != nil && (strings.Contains(err.Error(), "Injected") || strings.Contains(err.Error(), "forged")) {
				t.Fatalf("the error shows the value: %v", err)
			}
		}

		// The activity names headers, never their values.
		acts, _ := svc.Activities(ctx, admin, 20)
		b, _ = json.Marshal(acts)
		if strings.Contains(string(b), "coolify-token-value") || !strings.Contains(string(b), "headers Authorization, X-Api-Key") {
			t.Fatalf("activity %s", b)
		}
	})
}
