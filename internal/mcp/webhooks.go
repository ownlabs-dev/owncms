package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/owncms/internal/control"
)

type deliveryInfo struct {
	ID         string `json:"id" jsonschema:"the delivery's id, for redeliver_webhook"`
	EventID    string `json:"event_id" jsonschema:"the event's id, the same when it is sent again"`
	Event      string `json:"event" jsonschema:"what happened: entry.publish, entry.unpublish, entry.archive, entry.delete, entry.restore or test"`
	State      string `json:"state" jsonschema:"pending (will be sent or tried again), delivered or failed (given up)"`
	Attempts   int    `json:"attempts" jsonschema:"how often it was sent"`
	CreatedAt  string `json:"created_at" jsonschema:"when the event happened, RFC 3339 (UTC)"`
	LastAt     string `json:"last_attempt_at,omitempty" jsonschema:"when it was last sent, RFC 3339 (UTC)"`
	NextAt     string `json:"next_attempt_at,omitempty" jsonschema:"when it is tried next, RFC 3339 (UTC); empty if not"`
	StatusCode int    `json:"status_code" jsonschema:"the receiver's HTTP status of the last attempt; 0 if it did not answer"`
	Response   string `json:"response" jsonschema:"the start of the receiver's answer"`
	DurationMS int64  `json:"duration_ms" jsonschema:"how long the last attempt took, in milliseconds"`
	Error      string `json:"error" jsonschema:"what went wrong in the last attempt; empty if it was delivered"`
}

func deliveryOf(d control.Delivery) deliveryInfo {
	v := deliveryInfo{ID: d.ID, EventID: d.EventID, Event: d.Event, State: d.State, Attempts: d.Attempts, CreatedAt: stamp(d.CreatedAt),
		StatusCode: d.StatusCode, Response: d.Response, DurationMS: d.DurationMS, Error: d.Error}
	if d.LastAt != nil {
		v.LastAt = stamp(*d.LastAt)
	}
	if d.NextAt != nil {
		v.NextAt = stamp(*d.NextAt)
	}
	return v
}

type webhookInfo struct {
	ID        string        `json:"id" jsonschema:"the webhook's id"`
	Name      string        `json:"name" jsonschema:"what it is for"`
	URL       string        `json:"url" jsonschema:"the address that is called"`
	Events    []string      `json:"events" jsonschema:"the events sent to it"`
	Types     []string      `json:"types" jsonschema:"the content types whose entries it hears about; empty: all"`
	Enabled   bool          `json:"enabled" jsonschema:"whether events are sent to it"`
	Headers   []string      `json:"headers" jsonschema:"the names of the extra headers sent with every delivery; their values are never shown"`
	Version   int64         `json:"version" jsonschema:"pass it to update_webhook, so a change made by someone else in between is not overwritten"`
	CreatedBy string        `json:"created_by" jsonschema:"who added it"`
	Last      *deliveryInfo `json:"last_delivery,omitempty" jsonschema:"the newest delivery"`
}

func webhookOf(w control.Webhook) webhookInfo {
	v := webhookInfo{ID: w.ID, Name: w.Name, URL: w.URL, Events: w.Events, Types: w.Types, Enabled: w.Enabled, Headers: w.Headers, Version: w.Version, CreatedBy: w.CreatedBy}
	if w.Last != nil {
		d := deliveryOf(*w.Last)
		v.Last = &d
	}
	return v
}

type webhooksOutput struct {
	Webhooks []webhookInfo `json:"webhooks"`
}

type newWebhookOutput struct {
	webhookInfo
	Secret string `json:"secret" jsonschema:"the signing secret; it is shown only now. The receiver checks the X-Owncms-Signature header with it"`
}

type headerInput struct {
	Name  string `json:"name" jsonschema:"the header's name, e.g. Authorization or X-Api-Key"`
	Value string `json:"value,omitempty" jsonschema:"its value, e.g. Bearer <token>; kept secret and never shown again. In update_webhook leave it empty to keep the saved value"`
}

func headersOf(in []headerInput) []control.WebhookHeader {
	out := make([]control.WebhookHeader, len(in))
	for i, h := range in {
		out[i] = control.WebhookHeader{Name: h.Name, Value: h.Value}
	}
	return out
}

const eventsHint = "entry.publish, entry.unpublish, entry.archive, entry.delete, entry.restore"

type createWebhookInput struct {
	Site    string        `json:"site" jsonschema:"the site's key or id"`
	Name    string        `json:"name" jsonschema:"what it is for, e.g. Rebuild the website"`
	URL     string        `json:"url" jsonschema:"the https address to call with a POST when an event happens"`
	Events  []string      `json:"events" jsonschema:"the events to send, from entry.publish, entry.unpublish, entry.archive, entry.delete, entry.restore"`
	Types   []string      `json:"types,omitempty" jsonschema:"keys of content types whose entries count; leave out for all"`
	Enabled *bool         `json:"enabled,omitempty" jsonschema:"whether events are sent; default true"`
	Headers []headerInput `json:"headers,omitempty" jsonschema:"extra headers sent with every delivery, for receivers that want a key, e.g. Authorization: Bearer <token> for a deploy hook; at most 10"`
}

type updateWebhookInput struct {
	Site    string         `json:"site" jsonschema:"the site's key or id"`
	ID      string         `json:"id" jsonschema:"the webhook's id from list_webhooks"`
	Version int64          `json:"version,omitempty" jsonschema:"the version from list_webhooks; the change is refused if it changed since"`
	Name    *string        `json:"name,omitempty" jsonschema:"new name; leave out to keep it"`
	URL     *string        `json:"url,omitempty" jsonschema:"new address; leave out to keep it"`
	Events  *[]string      `json:"events,omitempty" jsonschema:"the complete new list of events; leave out to keep them"`
	Types   *[]string      `json:"types,omitempty" jsonschema:"the complete new list of content types, empty for all; leave out to keep them"`
	Enabled *bool          `json:"enabled,omitempty" jsonschema:"turn sending on or off; leave out to keep it"`
	Headers *[]headerInput `json:"headers,omitempty" jsonschema:"the complete new list of extra headers, [] for none; a header given without a value keeps its saved value; leave out to keep them"`
}

type webhookRefInput struct {
	Site string `json:"site" jsonschema:"the site's key or id"`
	ID   string `json:"id" jsonschema:"the webhook's id from list_webhooks"`
}

type deliveriesInput struct {
	Site  string `json:"site" jsonschema:"the site's key or id"`
	ID    string `json:"id" jsonschema:"the webhook's id from list_webhooks"`
	Limit int    `json:"limit,omitempty" jsonschema:"how many, newest first, 1 to 50; default 50"`
}

type deliveriesOutput struct {
	Deliveries []deliveryInfo `json:"deliveries"`
}

type redeliverInput struct {
	Site     string `json:"site" jsonschema:"the site's key or id"`
	ID       string `json:"id" jsonschema:"the webhook's id from list_webhooks"`
	Delivery string `json:"delivery" jsonschema:"the delivery's id from list_webhook_deliveries"`
}

func addWebhookTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:        "list_webhooks",
		Title:       "List a site's webhooks",
		Description: "List the addresses that are called when entries of a site are published, unpublished, archived, deleted or restored, each with its newest delivery. Administrators only.",
		Annotations: annotations("List a site's webhooks", true, false, true),
	}, func(ctx context.Context, c call, in siteRefInput) (webhooksOutput, error) {
		list, err := svc.Webhooks(ctx, c.actor, in.Site)
		out := webhooksOutput{Webhooks: []webhookInfo{}}
		for _, w := range list {
			out.Webhooks = append(out.Webhooks, webhookOf(w))
		}
		return out, err
	})

	add(s, &sdk.Tool{
		Name:  "create_webhook",
		Title: "Add a webhook",
		Description: "Add an https address that is called with a signed POST when entries of the site change (" + eventsHint + "), " +
			"for example to rebuild a static website or start a deployment (with an Authorization header). The signing secret is shown once; hand it to the user to keep, it is a secret. " +
			"Administrators only, and only when the user asked for one.",
		Annotations: annotations("Add a webhook", false, false, false),
	}, func(ctx context.Context, c call, in createWebhookInput) (newWebhookOutput, error) {
		w, err := svc.CreateWebhook(ctx, c.actor, in.Site, control.NewWebhook{Name: in.Name, URL: in.URL, Events: in.Events, Types: in.Types, Enabled: in.Enabled,
			Headers: headersOf(in.Headers)})
		return newWebhookOutput{webhookInfo: webhookOf(w.Webhook), Secret: w.Secret}, err
	})

	add(s, &sdk.Tool{
		Name:        "update_webhook",
		Title:       "Change a webhook",
		Description: "Change a webhook's name, address, events, content types or extra headers, or turn it on or off. Fields left out stay as they are. Administrators only.",
		Annotations: annotations("Change a webhook", false, false, true),
	}, func(ctx context.Context, c call, in updateWebhookInput) (webhookInfo, error) {
		change := control.WebhookChange{Version: in.Version, Name: in.Name, URL: in.URL,
			Events: in.Events, Types: in.Types, Enabled: in.Enabled}
		if in.Headers != nil {
			h := headersOf(*in.Headers)
			change.Headers = &h
		}
		w, err := svc.UpdateWebhook(ctx, c.actor, in.Site, in.ID, change)
		return webhookOf(w), err
	})

	add(s, &sdk.Tool{
		Name:        "delete_webhook",
		Title:       "Delete a webhook",
		Description: "Delete a webhook with its deliveries; its address is no longer called. Administrators only.",
		Annotations: annotations("Delete a webhook", false, true, true),
	}, func(ctx context.Context, c call, in webhookRefInput) (deletedOutput, error) {
		err := svc.DeleteWebhook(ctx, c.actor, in.Site, in.ID)
		return deletedOutput{Deleted: "webhook " + in.ID}, err
	})

	add(s, &sdk.Tool{
		Name:        "list_webhook_deliveries",
		Title:       "Show a webhook's deliveries",
		Description: "Show the newest events sent to a webhook (up to 50): whether they arrived, the receiver's answer, how long it took and when it is tried again. Administrators only.",
		Annotations: annotations("Show a webhook's deliveries", true, false, true),
	}, func(ctx context.Context, c call, in deliveriesInput) (deliveriesOutput, error) {
		list, err := svc.WebhookDeliveries(ctx, c.actor, in.Site, in.ID, in.Limit)
		out := deliveriesOutput{Deliveries: []deliveryInfo{}}
		for _, d := range list {
			out.Deliveries = append(out.Deliveries, deliveryOf(d))
		}
		return out, err
	})

	add(s, &sdk.Tool{
		Name:        "redeliver_webhook",
		Title:       "Send a delivery again",
		Description: "Send an event to a webhook again, right away, with the same content and event id. Answers how it went. Administrators only.",
		Annotations: annotations("Send a delivery again", false, false, false),
	}, func(ctx context.Context, c call, in redeliverInput) (deliveryInfo, error) {
		d, err := svc.RedeliverWebhook(ctx, c.actor, in.Site, in.ID, in.Delivery)
		return deliveryOf(d), err
	})

	add(s, &sdk.Tool{
		Name:        "test_webhook",
		Title:       "Send a test event",
		Description: "Send a test event (event \"test\", no entry) to a webhook right away, also when it is turned off, and answer how it went. Administrators only.",
		Annotations: annotations("Send a test event", false, false, false),
	}, func(ctx context.Context, c call, in webhookRefInput) (deliveryInfo, error) {
		d, err := svc.TestWebhook(ctx, c.actor, in.Site, in.ID)
		return deliveryOf(d), err
	})
}
