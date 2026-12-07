package control

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/ownlabs-dev/owncms/internal/store"
)

// Webhooks are addresses of a site that OwnCMS calls when its content
// changes, for example to rebuild a static site. Admins of the site manage
// them. Every change of an entry that a webhook wants is recorded as a
// delivery in the same transaction as the change (store.Event), and a
// background loop (runWebhooks) sends it: a POST with a JSON body, signed
// with the webhook's secret (HMAC-SHA256 over "<unix time>.<body>"),
// retried with growing pauses until the receiver answers 2xx or
// webhookRetries is used up. Only addresses on the public internet are
// called (checked for every address connected to); redirects are not
// followed. The secret is sealed with the secret key under
// webhookPurpose and shown once, when it is made.

// Events a webhook can want.
const (
	EventPublish   = "entry.publish"
	EventUnpublish = "entry.unpublish"
	EventArchive   = "entry.archive"
	EventDelete    = "entry.delete"
	EventRestore   = "entry.restore"
	// EventTest is only sent by TestWebhook.
	EventTest = "test"
)

// WebhookEvents are the events a webhook can want, in this order.
var WebhookEvents = []string{EventPublish, EventUnpublish, EventArchive, EventDelete, EventRestore}

// Stored-format names of webhooks: the prefix of secrets and the headers
// of every delivery.
const (
	WebhookSecretPrefix = "ocmw_"
	HeaderEvent         = "X-Owncms-Event"
	HeaderDelivery      = "X-Owncms-Delivery"
	HeaderSignature     = "X-Owncms-Signature"
)

const (
	maxWebhookHeaders  = 10
	maxHeaderValue     = 4096
	maxWebhooks        = 20
	maxWebhookURL      = 2000
	webhookTimeout     = 10 * time.Second
	webhookAnswerBytes = 1024
	// webhookBatch is how many due deliveries one round sends, and
	// webhookParallel how many at once.
	webhookBatch    = 50
	webhookParallel = 4
	webhookPoll     = 15 * time.Second
	// webhookLease keeps a delivery sent right away (a test, sending
	// again) from being picked up by the loop meanwhile; if the process
	// ends during it, the loop sends it after the lease.
	webhookLease = 2 * time.Minute
)

// webhookRetries are the pauses after a failed attempt; after the last
// one the delivery is given up.
var webhookRetries = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 12 * time.Hour}

// Webhook is what callers see of a webhook; its secret only once, in
// NewWebhookSecret.
type Webhook struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Events  []string `json:"events"`
	Types   []string `json:"types"`
	Enabled bool     `json:"enabled"`
	// Headers are the names of the extra headers; their values are never
	// shown.
	Headers   []string  `json:"headers"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by"`
	UpdatedAt time.Time `json:"updated_at"`
	// Last is the newest delivery, nil if there was none.
	Last *Delivery `json:"last_delivery"`
}

// NewWebhookSecret is a webhook with its secret, after it was made or the
// secret replaced.
type NewWebhookSecret struct {
	Webhook
	Secret string `json:"secret"`
}

// NewWebhook is a webhook to add. Types empty: every content type.
// Enabled nil: on.
type NewWebhook struct {
	Name    string
	URL     string
	Events  []string
	Types   []string
	Enabled *bool
	Headers []WebhookHeader
}

// WebhookHeader is an extra header sent with every delivery, such as
// Authorization for a receiver that wants a key. The value is sealed like
// the secret and never shown again; in a change, an empty value keeps the
// value of the header with that name.
type WebhookHeader struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
}

// WebhookChange changes a webhook; nil stays. Version is the version the
// change was made on (0: whatever is current).
type WebhookChange struct {
	Version int64
	Name    *string
	URL     *string
	Events  *[]string
	Types   *[]string
	Enabled *bool
	// Headers replaces all extra headers ([] removes them).
	Headers *[]WebhookHeader
}

// Delivery is one event sent to a webhook. State is "pending" (to be sent,
// NextAt says when), "delivered" or "failed" (given up). The rest
// describes the last attempt: the status code (0: no answer), the start of
// the answer, how long it took and what went wrong.
type Delivery struct {
	ID         string     `json:"id"`
	EventID    string     `json:"event_id"`
	Event      string     `json:"event"`
	State      string     `json:"state"`
	Attempts   int        `json:"attempts"`
	CreatedAt  time.Time  `json:"created_at"`
	LastAt     *time.Time `json:"last_attempt_at"`
	NextAt     *time.Time `json:"next_attempt_at"`
	StatusCode int        `json:"status_code"`
	Response   string     `json:"response"`
	DurationMS int64      `json:"duration_ms"`
	Error      string     `json:"error"`
	// Payload is the body sent, only when one delivery is asked for.
	Payload json.RawMessage `json:"payload,omitempty"`
}

// payload is the JSON body of a delivery.
type payload struct {
	ID    string        `json:"id"`
	Event string        `json:"event"`
	At    time.Time     `json:"at"`
	Site  string        `json:"site"`
	Entry *payloadEntry `json:"entry,omitempty"`
}

type payloadEntry struct {
	ID          string     `json:"id"`
	Type        string     `json:"type"`
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	PublishedAt *time.Time `json:"published_at"`
}

var (
	errWebhookNotFound  = errorf(NotFound, "webhook not found")
	errDeliveryNotFound = errorf(NotFound, "delivery not found")
)

// webhookPurpose binds a sealed secret to its webhook, and
// webhookHeadersPurpose its sealed headers.
func webhookPurpose(id string) string        { return "owncms:webhook:" + id }
func webhookHeadersPurpose(id string) string { return "owncms:webhook-headers:" + id }

// hooks is the state of sending: wake starts a round of the loop early;
// private allows addresses that are not on the public internet and plain
// http (tests and -webhooks-allow-private); send is the HTTP client.
type hooks struct {
	wake    chan struct{}
	private bool
	once    sync.Once
	client  *http.Client
}

// wakeHooks lets the loop send what was just recorded.
func (s *Service) wakeHooks() {
	select {
	case s.hooks.wake <- struct{}{}:
	default:
	}
}

func deliveryView(d store.Delivery) Delivery {
	return Delivery{ID: d.ID, EventID: d.EventID, Event: d.Event, State: d.State, Attempts: d.Attempts, CreatedAt: d.CreatedAt,
		LastAt: d.LastAt, NextAt: d.NextAt, StatusCode: d.StatusCode, Response: d.Response, DurationMS: d.DurationMS, Error: d.Error}
}

func (s *Service) webhookView(ctx context.Context, w store.Webhook) (Webhook, error) {
	v := Webhook{ID: w.ID, Name: w.Name, URL: w.URL, Events: w.Events, Types: w.Types, Enabled: w.Enabled, Version: w.Version,
		CreatedAt: w.CreatedAt, CreatedBy: w.CreatedBy, UpdatedAt: w.UpdatedAt, Headers: []string{}}
	// Headers that cannot be opened show no names; sending says why.
	headers, _ := s.webhookHeaders(w)
	for _, h := range headers {
		v.Headers = append(v.Headers, h.Name)
	}
	last, err := s.store.Deliveries(ctx, w.ID, 1)
	if err != nil {
		return Webhook{}, storeError(err)
	}
	if len(last) > 0 {
		d := deliveryView(last[0])
		v.Last = &d
	}
	return v, nil
}

// webhookURL checks the address a webhook calls: https (http only where
// addresses outside the public internet are allowed), a host, no user
// name or password, not an address of the server's own network.
func (s *Service) webhookURL(v string) (string, error) {
	v = strings.TrimSpace(v)
	u, err := url.Parse(v)
	example := "the address must be a complete https address such as https://example.com/rebuild"
	if err != nil || u.Host == "" || u.Hostname() == "" || u.Fragment != "" || !utf8.ValidString(v) {
		return "", errorf(Invalid, "%s", example)
	}
	if u.User != nil {
		return "", errorf(Invalid, "the address cannot contain a user name or password; put a secret into the path or check the signature instead")
	}
	if len(v) > maxWebhookURL {
		return "", errorf(Invalid, "the address can have at most %d characters", maxWebhookURL)
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && s.hooks.private:
	default:
		return "", errorf(Invalid, "%s", example)
	}
	if !s.hooks.private {
		host := strings.ToLower(u.Hostname())
		if ip, err := netip.ParseAddr(host); (err == nil && !publicAddr(ip)) || host == "localhost" || strings.HasSuffix(host, ".localhost") {
			return "", errorf(Invalid, "webhooks only call addresses on the public internet, not %s", u.Hostname())
		}
	}
	return u.String(), nil
}

func validEvents(v []string) ([]string, error) {
	out := []string{}
	for _, e := range v {
		e = strings.TrimSpace(e)
		if !slices.Contains(WebhookEvents, e) {
			return nil, errorf(Invalid, "%q is not an event; choose from %s", e, strings.Join(WebhookEvents, ", "))
		}
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		return nil, errorf(Invalid, "choose at least one event to send: %s", strings.Join(WebhookEvents, ", "))
	}
	slices.SortFunc(out, func(a, b string) int { return slices.Index(WebhookEvents, a) - slices.Index(WebhookEvents, b) })
	return out, nil
}

// validTypes checks that the content types are the site's.
func (s *Service) validTypes(ctx context.Context, site store.Site, v []string) ([]string, error) {
	out := []string{}
	if len(v) == 0 {
		return out, nil
	}
	types, err := s.store.ContentTypes(ctx, site.ID)
	if err != nil {
		return nil, storeError(err)
	}
	for _, k := range v {
		k = strings.TrimSpace(k)
		if !slices.ContainsFunc(types, func(t store.ContentType) bool { return t.Key == k }) {
			return nil, errorf(Invalid, "the site has no content type %q; leave the content types empty to send events of all of them", k)
		}
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (s *Service) sealWebhookSecret(id, secret string) (string, error) {
	if s.secrets == nil {
		return "", errorf(Unavailable, "webhooks need the secret key (secret.key in the data directory)")
	}
	return s.secrets.SealString(secret, webhookPurpose(id)), nil
}

func (s *Service) webhookSecret(w store.Webhook) (string, error) {
	if s.secrets == nil {
		return "", errorf(Unavailable, "the secret key is not available")
	}
	plain, err := s.secrets.OpenString(w.Secret, webhookPurpose(w.ID))
	if err != nil {
		slog.Error("could not open the secret of a webhook; was secret.key replaced?", "webhook", w.ID, "err", err)
		return "", errorf(Unavailable, "the secret of the webhook %q cannot be read; make a new one", w.Name)
	}
	return plain, nil
}

// reservedHeader says whether OwnCMS or HTTP itself sets a header, so a
// webhook cannot.
func reservedHeader(name string) bool {
	n := strings.ToLower(name)
	switch n {
	case "host", "content-type", "content-length", "content-encoding", "transfer-encoding", "connection", "keep-alive",
		"upgrade", "te", "trailer", "expect", "user-agent":
		return true
	}
	return strings.HasPrefix(n, "x-owncms-") || strings.HasPrefix(n, "proxy-")
}

func validHeaderName(n string) bool {
	if n == "" || len(n) > 100 {
		return false
	}
	for _, r := range n {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", r)) {
			return false
		}
	}
	return true
}

func validHeaderValue(v string) bool {
	for _, r := range v {
		if r < ' ' && r != '\t' || r == 0x7f {
			return false
		}
	}
	return utf8.ValidString(v)
}

// validHeaders checks a webhook's extra headers; an empty value takes the
// value of old's header with the same name. Messages name the header,
// never its value.
func validHeaders(in, old []WebhookHeader) ([]WebhookHeader, error) {
	if len(in) > maxWebhookHeaders {
		return nil, errorf(Invalid, "a webhook can send at most %d extra headers", maxWebhookHeaders)
	}
	out := []WebhookHeader{}
	for _, h := range in {
		name := strings.TrimSpace(h.Name)
		if !validHeaderName(name) {
			return nil, errorf(Invalid, "%q is not a header name; use letters, digits and hyphens, such as Authorization or X-Api-Key", name)
		}
		name = http.CanonicalHeaderKey(name)
		if reservedHeader(name) {
			return nil, errorf(Invalid, "the header %s is set by OwnCMS itself; choose another one", name)
		}
		if slices.ContainsFunc(out, func(o WebhookHeader) bool { return o.Name == name }) {
			return nil, errorf(Invalid, "the header %s is there twice", name)
		}
		value := strings.TrimSpace(h.Value)
		if value == "" {
			i := slices.IndexFunc(old, func(o WebhookHeader) bool { return strings.EqualFold(o.Name, name) })
			if i < 0 {
				return nil, errorf(Invalid, "enter a value for the header %s", name)
			}
			value = old[i].Value
		}
		if len(value) > maxHeaderValue || !validHeaderValue(value) {
			return nil, errorf(Invalid, "the value of the header %s can have at most %d characters and no line breaks", name, maxHeaderValue)
		}
		out = append(out, WebhookHeader{Name: name, Value: value})
	}
	return out, nil
}

// sealWebhookHeaders seals a webhook's headers ("" when there are none).
func (s *Service) sealWebhookHeaders(id string, h []WebhookHeader) (string, error) {
	if len(h) == 0 {
		return "", nil
	}
	if s.secrets == nil {
		return "", errorf(Unavailable, "webhooks need the secret key (secret.key in the data directory)")
	}
	b, err := json.Marshal(h)
	if err != nil {
		return "", newError(Internal, err)
	}
	return s.secrets.SealString(string(b), webhookHeadersPurpose(id)), nil
}

// webhookHeaders opens a webhook's headers.
func (s *Service) webhookHeaders(w store.Webhook) ([]WebhookHeader, error) {
	if w.Headers == "" {
		return nil, nil
	}
	if s.secrets == nil {
		return nil, errorf(Unavailable, "the secret key is not available")
	}
	plain, err := s.secrets.OpenString(w.Headers, webhookHeadersPurpose(w.ID))
	var out []WebhookHeader
	if err == nil {
		err = json.Unmarshal([]byte(plain), &out)
	}
	if err != nil {
		slog.Error("could not open the headers of a webhook; was secret.key replaced?", "webhook", w.ID, "err", err)
		return nil, errorf(Unavailable, "the headers of the webhook %q cannot be read; enter them again", w.Name)
	}
	return out, nil
}

func headerNames(h []WebhookHeader) string {
	names := make([]string, len(h))
	for i, v := range h {
		names[i] = v.Name
	}
	return strings.Join(names, ", ")
}

// webhookTarget names a webhook in the activity log: the site, its name
// and the host it calls (not the whole address, which may hold a secret).
func webhookTarget(site store.Site, w store.Webhook) string {
	return site.Name + " / " + w.Name
}

func webhookHost(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Host
	}
	return ""
}

// Webhooks lists the webhooks of a site, each with its newest delivery.
func (s *Service) Webhooks(ctx context.Context, a Actor, siteRef string) ([]Webhook, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return nil, err
	}
	if err := needAdminRead(a); err != nil {
		return nil, err
	}
	list, err := s.store.Webhooks(ctx, site.ID)
	if err != nil {
		return nil, storeError(err)
	}
	out := make([]Webhook, 0, len(list))
	for _, w := range list {
		v, err := s.webhookView(ctx, w)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// webhook finds a webhook of a site the actor may read.
func (s *Service) webhook(ctx context.Context, a Actor, siteRef, id string, write bool) (store.Site, store.Webhook, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return store.Site{}, store.Webhook{}, err
	}
	check := needAdminRead
	if write {
		check = needAdmin
	}
	if err := check(a); err != nil {
		return store.Site{}, store.Webhook{}, err
	}
	w, err := s.store.Webhook(ctx, site.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		return store.Site{}, store.Webhook{}, errWebhookNotFound
	}
	if err != nil {
		return store.Site{}, store.Webhook{}, storeError(err)
	}
	return site, w, nil
}

// Webhook returns a webhook of a site.
func (s *Service) Webhook(ctx context.Context, a Actor, siteRef, id string) (Webhook, error) {
	_, w, err := s.webhook(ctx, a, siteRef, id, false)
	if err != nil {
		return Webhook{}, err
	}
	return s.webhookView(ctx, w)
}

// CreateWebhook adds a webhook to a site and makes its secret, which is
// returned this once.
func (s *Service) CreateWebhook(ctx context.Context, a Actor, siteRef string, n NewWebhook) (NewWebhookSecret, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return NewWebhookSecret{}, err
	}
	if err := needAdmin(a); err != nil {
		return NewWebhookSecret{}, err
	}
	name, err := shortName(n.Name, "webhook (what it does, such as Rebuild the website)")
	if err != nil {
		return NewWebhookSecret{}, err
	}
	address, err := s.webhookURL(n.URL)
	if err != nil {
		return NewWebhookSecret{}, err
	}
	events, err := validEvents(n.Events)
	if err != nil {
		return NewWebhookSecret{}, err
	}
	types, err := s.validTypes(ctx, site, n.Types)
	if err != nil {
		return NewWebhookSecret{}, err
	}
	list, err := s.store.Webhooks(ctx, site.ID)
	if err != nil {
		return NewWebhookSecret{}, storeError(err)
	}
	if len(list) >= maxWebhooks {
		return NewWebhookSecret{}, errorf(Conflict, "a site can have at most %d webhooks; delete one that is no longer used", maxWebhooks)
	}
	headers, err := validHeaders(n.Headers, nil)
	if err != nil {
		return NewWebhookSecret{}, err
	}
	id := store.NewID()
	secret := WebhookSecretPrefix + randomString(32)
	sealed, err := s.sealWebhookSecret(id, secret)
	if err != nil {
		return NewWebhookSecret{}, err
	}
	sealedHeaders, err := s.sealWebhookHeaders(id, headers)
	if err != nil {
		return NewWebhookSecret{}, err
	}
	enabled := n.Enabled == nil || *n.Enabled
	w, err := s.store.CreateWebhook(ctx, store.Webhook{ID: id, SiteID: site.ID, Name: name, URL: address, Events: events, Types: types,
		Enabled: enabled, Secret: sealed, Headers: sealedHeaders, CreatedBy: a.label()})
	if err != nil {
		return NewWebhookSecret{}, storeError(err)
	}
	detail := webhookHost(w.URL) + "; " + strings.Join(events, ", ")
	if len(headers) > 0 {
		detail += "; headers " + headerNames(headers)
	}
	s.record(ctx, a, "webhook.create", webhookTarget(site, w), detail)
	v, err := s.webhookView(ctx, w)
	return NewWebhookSecret{Webhook: v, Secret: secret}, err
}

// UpdateWebhook changes a webhook.
func (s *Service) UpdateWebhook(ctx context.Context, a Actor, siteRef, id string, c WebhookChange) (Webhook, error) {
	site, w, err := s.webhook(ctx, a, siteRef, id, true)
	if err != nil {
		return Webhook{}, err
	}
	if c.Version != 0 {
		w.Version = c.Version
	}
	var what []string
	if c.Name != nil {
		if w.Name, err = shortName(*c.Name, "webhook"); err != nil {
			return Webhook{}, err
		}
	}
	if c.URL != nil {
		next, err := s.webhookURL(*c.URL)
		if err != nil {
			return Webhook{}, err
		}
		if next != w.URL {
			what = append(what, "address "+webhookHost(next))
		}
		w.URL = next
	}
	if c.Events != nil {
		if w.Events, err = validEvents(*c.Events); err != nil {
			return Webhook{}, err
		}
		what = append(what, "events "+strings.Join(w.Events, ", "))
	}
	if c.Types != nil {
		if w.Types, err = s.validTypes(ctx, site, *c.Types); err != nil {
			return Webhook{}, err
		}
	}
	if c.Headers != nil {
		// Old headers that cannot be opened are dropped; values given
		// again replace them.
		old, _ := s.webhookHeaders(w)
		next, err := validHeaders(*c.Headers, old)
		if err != nil {
			return Webhook{}, err
		}
		if w.Headers, err = s.sealWebhookHeaders(w.ID, next); err != nil {
			return Webhook{}, err
		}
		if len(next) == 0 {
			what = append(what, "no headers")
		} else {
			what = append(what, "headers "+headerNames(next))
		}
	}
	if c.Enabled != nil && *c.Enabled != w.Enabled {
		w.Enabled = *c.Enabled
		what = append(what, map[bool]string{true: "turned on", false: "turned off"}[w.Enabled])
	}
	w.UpdatedBy = a.label()
	saved, err := s.store.UpdateWebhook(ctx, w)
	if err != nil {
		return Webhook{}, storeError(err)
	}
	s.record(ctx, a, "webhook.update", webhookTarget(site, saved), strings.Join(what, "; "))
	return s.webhookView(ctx, saved)
}

// RotateWebhookSecret replaces a webhook's secret with a new one, returned
// this once; the old one stops working at once.
func (s *Service) RotateWebhookSecret(ctx context.Context, a Actor, siteRef, id string) (NewWebhookSecret, error) {
	site, w, err := s.webhook(ctx, a, siteRef, id, true)
	if err != nil {
		return NewWebhookSecret{}, err
	}
	secret := WebhookSecretPrefix + randomString(32)
	if w.Secret, err = s.sealWebhookSecret(w.ID, secret); err != nil {
		return NewWebhookSecret{}, err
	}
	w.UpdatedBy = a.label()
	saved, err := s.store.UpdateWebhook(ctx, w)
	if err != nil {
		return NewWebhookSecret{}, storeError(err)
	}
	s.record(ctx, a, "webhook.rotate", webhookTarget(site, saved), "")
	v, err := s.webhookView(ctx, saved)
	return NewWebhookSecret{Webhook: v, Secret: secret}, err
}

// DeleteWebhook removes a webhook with its deliveries.
func (s *Service) DeleteWebhook(ctx context.Context, a Actor, siteRef, id string) error {
	site, w, err := s.webhook(ctx, a, siteRef, id, true)
	if err != nil {
		return err
	}
	if _, err := s.store.DeleteWebhook(ctx, site.ID, w.ID); err != nil {
		return storeError(err)
	}
	s.record(ctx, a, "webhook.delete", webhookTarget(site, w), webhookHost(w.URL))
	return nil
}

// WebhookDeliveries lists the newest deliveries of a webhook (at most
// store.KeepDeliveries are kept).
func (s *Service) WebhookDeliveries(ctx context.Context, a Actor, siteRef, id string, limit int) ([]Delivery, error) {
	_, w, err := s.webhook(ctx, a, siteRef, id, false)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > store.KeepDeliveries {
		limit = store.KeepDeliveries
	}
	list, err := s.store.Deliveries(ctx, w.ID, limit)
	if err != nil {
		return nil, storeError(err)
	}
	out := make([]Delivery, len(list))
	for i, d := range list {
		out[i] = deliveryView(d)
	}
	return out, nil
}

// WebhookDelivery returns one delivery with the body that was sent.
func (s *Service) WebhookDelivery(ctx context.Context, a Actor, siteRef, id, deliveryID string) (Delivery, error) {
	_, w, err := s.webhook(ctx, a, siteRef, id, false)
	if err != nil {
		return Delivery{}, err
	}
	d, err := s.store.Delivery(ctx, w.ID, deliveryID)
	if errors.Is(err, store.ErrNotFound) {
		return Delivery{}, errDeliveryNotFound
	}
	if err != nil {
		return Delivery{}, storeError(err)
	}
	v := deliveryView(d)
	v.Payload = json.RawMessage(d.Payload)
	return v, nil
}

// RedeliverWebhook sends a delivery's event again, as a new delivery with
// the same body (and event id), right away; if that fails, it is retried
// like any other.
func (s *Service) RedeliverWebhook(ctx context.Context, a Actor, siteRef, id, deliveryID string) (Delivery, error) {
	site, w, err := s.webhook(ctx, a, siteRef, id, true)
	if err != nil {
		return Delivery{}, err
	}
	old, err := s.store.Delivery(ctx, w.ID, deliveryID)
	if errors.Is(err, store.ErrNotFound) {
		return Delivery{}, errDeliveryNotFound
	}
	if err != nil {
		return Delivery{}, storeError(err)
	}
	// One still waiting for its next attempt stops: the new delivery
	// takes its place, so the receiver does not get the event twice.
	if old.State == store.DeliveryPending {
		old.State, old.NextAt, old.Error = store.DeliveryFailed, nil, "sent again by hand as a new delivery"
		if err := s.store.SaveAttempt(ctx, old); err != nil {
			return Delivery{}, storeError(err)
		}
	}
	d, err := s.sendNow(ctx, w, store.Delivery{WebhookID: w.ID, EventID: old.EventID, Event: old.Event, Payload: old.Payload})
	if err != nil {
		return Delivery{}, err
	}
	s.record(ctx, a, "webhook.redeliver", webhookTarget(site, w), old.Event)
	return deliveryView(d), nil
}

// TestWebhook sends a test event to a webhook right away, also when it is
// turned off, and returns how it went. It is not retried.
func (s *Service) TestWebhook(ctx context.Context, a Actor, siteRef, id string) (Delivery, error) {
	site, w, err := s.webhook(ctx, a, siteRef, id, true)
	if err != nil {
		return Delivery{}, err
	}
	eventID := store.NewID()
	body, err := json.Marshal(payload{ID: eventID, Event: EventTest, At: s.now().UTC().Truncate(time.Second), Site: site.Key})
	if err != nil {
		return Delivery{}, newError(Internal, err)
	}
	d, err := s.sendNow(ctx, w, store.Delivery{WebhookID: w.ID, EventID: eventID, Event: EventTest, Payload: string(body)})
	if err != nil {
		return Delivery{}, err
	}
	s.record(ctx, a, "webhook.test", webhookTarget(site, w), "")
	return deliveryView(d), nil
}

// sendNow stores a delivery and makes its first attempt right away.
func (s *Service) sendNow(ctx context.Context, w store.Webhook, d store.Delivery) (store.Delivery, error) {
	lease := s.now().Add(webhookLease)
	d.State, d.NextAt = store.DeliveryPending, &lease
	d, err := s.store.AddDelivery(ctx, d)
	if err != nil {
		return store.Delivery{}, storeError(err)
	}
	return s.attempt(context.WithoutCancel(ctx), w, d), nil
}

// entryEvent is the event of an entry's change for the site's webhooks.
func (s *Service) entryEvent(site store.Site, t ContentType, name string) *store.Event {
	return &store.Event{Name: name, TypeKey: t.Key, Payload: func(e store.Entry, id string, at time.Time) (string, error) {
		values := e.Published
		if values == "" {
			values = e.Draft
		}
		title := t.Schema.Title(decodeValues(values), append([]string{site.DefaultLanguage}, site.Languages...)...)
		b, err := json.Marshal(payload{ID: id, Event: name, At: at.UTC(), Site: site.Key, Entry: &payloadEntry{ID: e.ID, Type: t.Key,
			Slug: e.Slug, Title: title, PublishedAt: e.PublishedAt}})
		return string(b), err
	}}
}

// Sign returns the signature header of a delivery: "t=<unix>,v1=<hex>",
// where v1 is the HMAC-SHA256 with the secret of "<unix>.<body>".
func Sign(secret string, at time.Time, body []byte) string {
	t := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(t + "."))
	mac.Write(body)
	return "t=" + t + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// hookClient calls webhooks: only public addresses (unless allowed), no
// proxy, no redirects, webhookTimeout for everything.
func (s *Service) hookClient() *http.Client {
	s.hooks.once.Do(func() {
		dialer := &net.Dialer{Timeout: webhookTimeout, Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || (!s.hooks.private && !publicAddr(ip)) {
				return errNotPublic
			}
			return nil
		}}
		s.hooks.client = &http.Client{
			Timeout: webhookTimeout,
			Transport: &http.Transport{
				Proxy:                  nil,
				DialContext:            dialer.DialContext,
				TLSHandshakeTimeout:    webhookTimeout,
				ResponseHeaderTimeout:  webhookTimeout,
				MaxResponseHeaderBytes: 64 << 10,
				MaxIdleConnsPerHost:    2,
				IdleConnTimeout:        time.Minute,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	})
	return s.hooks.client
}

// attempt sends a delivery once and records how it went: delivered on a
// 2xx answer, else pending with the next pause, or failed when the
// pauses are used up (a test event is never retried).
func (s *Service) attempt(ctx context.Context, w store.Webhook, d store.Delivery) store.Delivery {
	// Whole seconds in UTC, as the store keeps them.
	now := s.now().UTC().Truncate(time.Second)
	d.Attempts++
	d.LastAt = &now
	d.StatusCode, d.Response, d.Error, d.DurationMS = 0, "", "", 0
	secret, err := s.webhookSecret(w)
	var headers []WebhookHeader
	if err == nil {
		headers, err = s.webhookHeaders(w)
	}
	if err != nil {
		d.Error = err.Error()
	} else if !w.Enabled && d.Event != EventTest {
		d.Error = "the webhook is turned off"
	} else {
		d.StatusCode, d.Response, d.DurationMS, d.Error = s.post(ctx, w, d, secret, headers, now)
	}
	switch {
	case d.Error == "" && d.StatusCode >= 200 && d.StatusCode < 300:
		d.State, d.NextAt = store.DeliveryDelivered, nil
	case d.Event == EventTest || !w.Enabled || d.Attempts > len(webhookRetries):
		d.State, d.NextAt = store.DeliveryFailed, nil
	default:
		next := now.Add(webhookRetries[d.Attempts-1])
		d.State, d.NextAt = store.DeliveryPending, &next
	}
	if d.Error == "" && d.State != store.DeliveryDelivered {
		d.Error = fmt.Sprintf("the receiver answered %d", d.StatusCode)
	}
	if err := s.store.SaveAttempt(ctx, d); err != nil {
		slog.Error("could not record a webhook delivery", "webhook", w.ID, "delivery", d.ID, "err", err)
	}
	return d
}

// post sends the body and returns the status code, the start of the
// answer, how long it took and what went wrong ("" when there was an
// answer).
func (s *Service) post(ctx context.Context, w store.Webhook, d store.Delivery, secret string, headers []WebhookHeader, at time.Time) (int, string, int64, string) {
	ctx, cancel := context.WithTimeout(ctx, webhookTimeout)
	defer cancel()
	body := []byte(d.Payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, strings.NewReader(d.Payload))
	if err != nil {
		return 0, "", 0, "the address cannot be called"
	}
	for _, h := range headers {
		req.Header.Set(h.Name, h.Value)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "OwnCMS/"+s.version)
	req.Header.Set(HeaderEvent, d.Event)
	req.Header.Set(HeaderDelivery, d.ID)
	req.Header.Set(HeaderSignature, Sign(secret, at, body))
	start := time.Now()
	res, err := s.hookClient().Do(req)
	if err != nil {
		return 0, "", time.Since(start).Milliseconds(), plainFetchError(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, webhookAnswerBytes))
	io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	return res.StatusCode, strings.ToValidUTF8(string(raw), "�"), time.Since(start).Milliseconds(), ""
}

// deliverDue sends the deliveries that are due, a few at once, and says
// whether there may be more.
func (s *Service) deliverDue(ctx context.Context) bool {
	due, err := s.store.DueDeliveries(ctx, s.now(), webhookBatch)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("could not load the webhook deliveries that are due", "err", err)
		}
		return false
	}
	if len(due) == 0 {
		return false
	}
	ids := []string{}
	for _, d := range due {
		if !slices.Contains(ids, d.WebhookID) {
			ids = append(ids, d.WebhookID)
		}
	}
	hooks, err := s.store.WebhooksByID(ctx, ids)
	if err != nil {
		slog.Warn("could not load webhooks", "err", err)
		return false
	}
	// Each webhook gets its deliveries one after the other, in the order
	// they were recorded; several webhooks at once.
	var wg sync.WaitGroup
	slots := make(chan struct{}, webhookParallel)
	for _, id := range ids {
		w, ok := hooks[id]
		if !ok {
			continue
		}
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			for _, d := range due {
				if d.WebhookID == id && ctx.Err() == nil {
					s.attempt(ctx, w, d)
				}
			}
		}()
	}
	wg.Wait()
	return len(due) == webhookBatch
}

// runWebhooks sends deliveries when they are due: right after a change
// recorded some (wakeHooks), else every webhookPoll.
func (s *Service) runWebhooks(ctx context.Context) {
	for {
		for s.deliverDue(ctx) && ctx.Err() == nil {
		}
		select {
		case <-ctx.Done():
			return
		case <-s.hooks.wake:
		case <-time.After(webhookPoll):
		}
	}
}
