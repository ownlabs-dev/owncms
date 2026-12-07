---
type: Subsystem
title: Webhooks
description: Addresses of a site called with a signed POST when entries are published, unpublished, archived, deleted or restored; events recorded in the change's transaction, sent by a background loop with retries.
tags: [webhooks, outbox, hmac, ssrf]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T19:00:00Z }
sources:
  - id: webhooks-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/webhooks.go
    title: internal/control/webhooks.go
  - id: store-webhooks-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/store/webhooks.go
    title: internal/store/webhooks.go
  - id: fetch-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/fetch.go
    title: internal/control/fetch.go
  - id: wiki
    resource: https://github.com/ownlabs-dev/owncms/wiki/Webhooks
    title: wiki Webhooks
---

# How it works

A webhook is a row in `webhooks` (site, name, URL, events, content types,
on/off, the secret sealed under `owncms:webhook:<id>`). Admins of the site
manage them (`needAdmin`, reading `needAdminRead`); like content keys they
belong to the site, and a write token of an admin may manage them, so an
AI program can set up a rebuild hook. The secret (`ocmw_` + 32 random
bytes) is returned only by create and by "make a new secret".

**Extra headers.** Up to 10 headers (`WebhookHeader`: name, value) are sent
with every delivery, for receivers that want a key, such as a deploy hook
that wants `Authorization: Bearer <token>` (Coolify's
`POST /api/v1/deploy?uuid=…`). They are kept as one sealed JSON list in
`webhooks.headers`, under their own purpose `owncms:webhook-headers:<id>`,
so rotating the secret leaves them alone. Only the names come back
(`Webhook.Headers`); a change replaces the whole list, and a header given
without a value keeps the saved value of the header with that name. Names
are HTTP tokens, put in canonical form; the headers OwnCMS or HTTP set
(`Host`, `Content-Type`, `Content-Length`, `User-Agent`, `X-Owncms-*`,
`Proxy-*`, …) are refused; values have no control characters and at most
4096 bytes. They are set before OwnCMS's own headers.

**Outbox in the same transaction.** `store.Change` carries an optional
`Event`; `addRevision` calls `addEvent` inside the transaction of the
change, which writes one row in `webhook_deliveries` per enabled webhook of
the site that wants the event and the content type (state `pending`,
`next_at` now, the JSON payload built from the entry as stored). So an
event exists exactly when the change committed, also across a crash.
Events: `entry.publish` (also `create` with publish), `entry.unpublish`,
`entry.archive`, `entry.delete` (to the bin), `entry.restore`; unarchive
and edits of the draft send nothing. The payload names the entry (id,
type, slug, title, `published_at`), never its values.

**Sending.** `Service.Run` starts `runWebhooks`: it sends due deliveries
(`DueDeliveries`, batches of 50), each webhook's in order, up to 4
webhooks at once, right after a change (`wakeHooks`) and otherwise every
15 s. An attempt POSTs with `X-Owncms-Event`, `X-Owncms-Delivery` and
`X-Owncms-Signature: t=<unix>,v1=<hex HMAC-SHA256(secret, "<t>.<body>")>`
(`control.Sign`), 10 s for everything, no redirects followed, the answer
read up to 1 KB. 2xx is delivered; otherwise retried after 1 min, 5 min,
30 min, 2 h, 12 h (`webhookRetries`) and then `failed`. A test event
(`test`) and "send again" are stored with a lease (`next_at` +2 min) and
attempted synchronously; a test is never retried, a redelivery is a new
row with the same payload and event id, and stops the original if it was
still waiting. The last 50 deliveries per webhook are kept
(`store.KeepDeliveries`; pending ones are never dropped).

**Only public addresses.** URLs must be `https` and not name a private or
loopback address or `localhost`; at send time the dialer's `Control`
checks every address actually connected to with `publicAddr` (the check of
fetching media), so DNS names that lead to private addresses are refused
too. `-webhooks-allow-private` (`Config.WebhooksAllowPrivate`) lifts both
and allows plain `http`, for trying webhooks out locally and for tests.
`GET /api/session` tells a signed-in person whether it is on
(`webhooks_allow_private`), so the form for an address says which
addresses are called.

**Secrets.** The secret and the values of extra headers: never logged,
never in the activity log (which names the webhook, the host and the names
of the headers only, since URLs of build hooks often hold a secret),
never in answers after creation. Without `secret.key` webhooks cannot be
made (`Unavailable`).

# Limits

One process sends: two OwnCMS processes on one Postgres would both send
(the store assumes one process anyway). A delivery being retried by the
loop at the same moment as it is sent again by hand can arrive twice;
receivers should skip events by `id`.

# Where it shows

Admin API below `/api/sites/{ref}/webhooks` (`internal/api/webhooks.go`),
MCP tools `list_webhooks`, `create_webhook`, `update_webhook`,
`delete_webhook`, `list_webhook_deliveries`, `redeliver_webhook`,
`test_webhook`, and in the web interface a section on a site's settings
with a page per webhook (`web/src/modules/sites/webhooks/`). Tests:
`internal/control/webhooks_test.go` (every database, injectable clock),
`cmd/owncms/webhooks_test.go`, `internal/mcp/webhooks_test.go`.[^webhooks-go] [^store-webhooks-go] [^fetch-go] [^wiki]

[^webhooks-go]: internal/control/webhooks.go
[^store-webhooks-go]: internal/store/webhooks.go
[^fetch-go]: internal/control/fetch.go
[^wiki]: wiki Webhooks
