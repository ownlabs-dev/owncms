package store

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// Webhook is an address of a site that is called when its content
// changes. Secret is the sealed signing secret, Headers the sealed extra
// headers ("" when there are none).
type Webhook struct {
	ID        string
	SiteID    string
	Name      string
	URL       string
	Events    []string
	Types     []string
	Enabled   bool
	Secret    string
	Headers   string
	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy string
	UpdatedBy string
}

// Delivery states.
const (
	DeliveryPending   = "pending"
	DeliveryDelivered = "delivered"
	DeliveryFailed    = "failed"
)

// Delivery is one event sent, or to be sent, to a webhook.
type Delivery struct {
	ID         string
	WebhookID  string
	EventID    string
	Event      string
	Payload    string
	State      string
	Attempts   int
	NextAt     *time.Time
	LastAt     *time.Time
	StatusCode int
	Response   string
	DurationMS int64
	Error      string
	CreatedAt  time.Time
}

// Event is what a change of an entry tells the site's webhooks, recorded
// in the transaction of the change (see addRevision): one delivery per
// enabled webhook that wants the event and the content type.
type Event struct {
	// Name is the event, such as "entry.publish"; TypeKey the content
	// type's key.
	Name    string
	TypeKey string
	// Payload makes the body sent from the entry as stored after the
	// change, the event's id and its time.
	Payload func(e Entry, id string, at time.Time) (string, error)
}

// KeepDeliveries is how many deliveries of a webhook are kept; older
// ones that are finished go.
const KeepDeliveries = 50

var (
	errWebhookNotFound  = notFoundf("webhook not found")
	errDeliveryNotFound = notFoundf("delivery not found")
	errWebhookChanged   = conflictf("someone else changed the webhook in the meantime; load it again and repeat the change")
)

func webhookOf(r webhookRow) Webhook {
	return Webhook{ID: r.ID, SiteID: r.SiteID, Name: r.Name, URL: r.URL, Events: nonNil(r.Events), Types: nonNil(r.Types),
		Enabled: r.Enabled, Secret: r.Secret, Headers: r.Headers, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		CreatedBy: r.CreatedBy, UpdatedBy: r.UpdatedBy}
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func deliveryOf(r webhookDeliveryRow) Delivery {
	return Delivery{ID: r.ID, WebhookID: r.WebhookID, EventID: r.EventID, Event: r.Event, Payload: r.Payload, State: r.State,
		Attempts: r.Attempts, NextAt: r.NextAt, LastAt: r.LastAt, StatusCode: r.StatusCode, Response: r.Response,
		DurationMS: r.DurationMS, Error: r.Error, CreatedAt: r.CreatedAt}
}

// CreateWebhook stores a new webhook with the id w.ID (its sealed secret
// names it).
func (s *Store) CreateWebhook(ctx context.Context, w Webhook) (Webhook, error) {
	now := s.now()
	row := webhookRow{ID: w.ID, SiteID: w.SiteID, Name: w.Name, URL: w.URL, Events: nonNil(w.Events), Types: nonNil(w.Types),
		Enabled: w.Enabled, Secret: w.Secret, Headers: w.Headers, CreatedAt: now, UpdatedAt: now, CreatedBy: w.CreatedBy, UpdatedBy: w.CreatedBy}
	if err := s.r.webhooks.Create(ctx, &row); err != nil {
		if errors.Is(err, ablage.ErrReference) {
			return Webhook{}, errSiteNotFound
		}
		return Webhook{}, dup(err, conflictf("this webhook exists already"))
	}
	return webhookOf(row), nil
}

// Webhooks lists the webhooks of a site in the order they were made.
func (s *Store) Webhooks(ctx context.Context, siteID string) ([]Webhook, error) {
	rows, err := s.r.webhooks.Find(ctx, ablage.Query{Where: ablage.Eq("site_id", siteID), OrderBy: byCreation})
	if err != nil {
		return nil, err
	}
	out := make([]Webhook, len(rows))
	for i, r := range rows {
		out[i] = webhookOf(r)
	}
	return out, nil
}

// Webhook returns a webhook of a site; one of another site is not found.
func (s *Store) Webhook(ctx context.Context, siteID, id string) (Webhook, error) {
	if id == "" {
		return Webhook{}, errWebhookNotFound
	}
	row, err := s.r.webhooks.Get(ctx, id)
	if err != nil {
		return Webhook{}, missing(err, errWebhookNotFound)
	}
	if row.SiteID != siteID {
		return Webhook{}, errWebhookNotFound
	}
	return webhookOf(row), nil
}

// UpdateWebhook changes a webhook's name, address, events, types, switch,
// secret and headers if its version is still w.Version.
func (s *Store) UpdateWebhook(ctx context.Context, w Webhook) (Webhook, error) {
	var out webhookRow
	err := s.tx(ctx, func(r repos) error {
		cur, err := r.webhooks.Get(ctx, w.ID)
		if err != nil || cur.SiteID != w.SiteID {
			return missing(err, errWebhookNotFound)
		}
		if cur.Version != w.Version {
			return errWebhookChanged
		}
		cur.Name, cur.URL, cur.Events, cur.Types, cur.Enabled, cur.Secret = w.Name, w.URL, nonNil(w.Events), nonNil(w.Types), w.Enabled, w.Secret
		cur.Headers = w.Headers
		cur.UpdatedBy, cur.UpdatedAt = w.UpdatedBy, s.now()
		if err := r.webhooks.Replace(ctx, &cur); err != nil {
			if errors.Is(err, ablage.ErrStale) {
				return errWebhookChanged
			}
			return missing(err, errWebhookNotFound)
		}
		out = cur
		return nil
	})
	if err != nil {
		return Webhook{}, err
	}
	return webhookOf(out), nil
}

// DeleteWebhook removes a webhook of a site with its deliveries.
func (s *Store) DeleteWebhook(ctx context.Context, siteID, id string) (Webhook, error) {
	w, err := s.Webhook(ctx, siteID, id)
	if err != nil {
		return Webhook{}, err
	}
	if _, err := s.r.webhooks.DeleteWhere(ctx, ablage.And(ablage.Eq("id", id), ablage.Eq("site_id", siteID))); err != nil {
		return Webhook{}, err
	}
	return w, nil
}

// WebhooksByID returns the webhooks with the ids, by id.
func (s *Store) WebhooksByID(ctx context.Context, ids []string) (map[string]Webhook, error) {
	out := map[string]Webhook{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.r.webhooks.Find(ctx, ablage.Query{Where: ablage.In("id", ids...)})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = webhookOf(r)
	}
	return out, nil
}

// addEvent records an event of a change in its transaction: a delivery
// for every enabled webhook of the entry's site that wants it, due now.
func (s *Store) addEvent(ctx context.Context, r repos, row entryRow, ev *Event) error {
	hooks, err := r.webhooks.Find(ctx, ablage.Query{Where: ablage.And(ablage.Eq("site_id", row.SiteID), ablage.Eq("enabled", true)), OrderBy: byCreation})
	if err != nil {
		return err
	}
	var payload string
	id := NewID()
	now := s.now()
	for _, h := range hooks {
		if !slices.Contains(h.Events, ev.Name) || (len(h.Types) > 0 && !slices.Contains(h.Types, ev.TypeKey)) {
			continue
		}
		if payload == "" {
			if payload, err = ev.Payload(entryOf(row), id, now); err != nil {
				return err
			}
		}
		if err := addDelivery(ctx, r, &webhookDeliveryRow{WebhookID: h.ID, EventID: id, Event: ev.Name, Payload: payload,
			State: DeliveryPending, NextAt: &now, CreatedAt: now}); err != nil {
			return err
		}
	}
	return nil
}

// addDelivery stores a delivery and drops the finished ones of its
// webhook beyond KeepDeliveries.
func addDelivery(ctx context.Context, r repos, d *webhookDeliveryRow) error {
	if err := r.hookSends.Create(ctx, d); err != nil {
		if errors.Is(err, ablage.ErrReference) {
			return errWebhookNotFound
		}
		return err
	}
	old, err := r.hookSends.Find(ctx, ablage.Query{Where: ablage.Eq("webhook_id", d.WebhookID),
		OrderBy: []ablage.Order{ablage.Desc("created_at"), ablage.Desc("id")}, Offset: KeepDeliveries, Limit: 1000})
	if err != nil {
		return err
	}
	var drop []string
	for _, o := range old {
		if o.State != DeliveryPending {
			drop = append(drop, o.ID)
		}
	}
	if len(drop) > 0 {
		_, err = r.hookSends.DeleteWhere(ctx, ablage.In("id", drop...))
	}
	return err
}

// AddDelivery stores a delivery made outside a change of an entry (a test
// event, a delivery sent again); ID and CreatedAt are set here.
func (s *Store) AddDelivery(ctx context.Context, d Delivery) (Delivery, error) {
	row := webhookDeliveryRow{WebhookID: d.WebhookID, EventID: d.EventID, Event: d.Event, Payload: d.Payload, State: d.State,
		Attempts: d.Attempts, NextAt: secondsPtr(d.NextAt), CreatedAt: s.now()}
	if row.EventID == "" {
		row.EventID = NewID()
	}
	err := s.tx(ctx, func(r repos) error { return addDelivery(ctx, r, &row) })
	if err != nil {
		return Delivery{}, err
	}
	return deliveryOf(row), nil
}

// Deliveries lists the deliveries of a webhook, the newest first.
func (s *Store) Deliveries(ctx context.Context, webhookID string, limit int) ([]Delivery, error) {
	rows, err := s.r.hookSends.Find(ctx, ablage.Query{Where: ablage.Eq("webhook_id", webhookID),
		OrderBy: []ablage.Order{ablage.Desc("created_at"), ablage.Desc("id")}, Limit: limit})
	if err != nil {
		return nil, err
	}
	out := make([]Delivery, len(rows))
	for i, r := range rows {
		out[i] = deliveryOf(r)
	}
	return out, nil
}

// Delivery returns a delivery of a webhook.
func (s *Store) Delivery(ctx context.Context, webhookID, id string) (Delivery, error) {
	if id == "" {
		return Delivery{}, errDeliveryNotFound
	}
	row, err := s.r.hookSends.Get(ctx, id)
	if err != nil {
		return Delivery{}, missing(err, errDeliveryNotFound)
	}
	if row.WebhookID != webhookID {
		return Delivery{}, errDeliveryNotFound
	}
	return deliveryOf(row), nil
}

// DueDeliveries returns pending deliveries whose next attempt is due at
// now, the oldest first.
func (s *Store) DueDeliveries(ctx context.Context, now time.Time, limit int) ([]Delivery, error) {
	rows, err := s.r.hookSends.Find(ctx, ablage.Query{Where: ablage.And(ablage.Eq("state", DeliveryPending), ablage.Lte("next_at", seconds(now))),
		OrderBy: []ablage.Order{ablage.Asc("next_at"), ablage.Asc("id")}, Limit: limit})
	if err != nil {
		return nil, err
	}
	out := make([]Delivery, len(rows))
	for i, r := range rows {
		out[i] = deliveryOf(r)
	}
	return out, nil
}

// SaveAttempt records the outcome of an attempt: state, attempts, next
// attempt and what the receiver answered.
func (s *Store) SaveAttempt(ctx context.Context, d Delivery) error {
	set := ablage.Row{"state": d.State, "attempts": d.Attempts, "next_at": secondsPtr(d.NextAt), "last_at": secondsPtr(d.LastAt),
		"status_code": d.StatusCode, "response": d.Response, "duration_ms": d.DurationMS, "error": d.Error}
	return missing(s.r.hookSends.Patch(ctx, d.ID, set), errDeliveryNotFound)
}
