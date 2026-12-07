# Webhooks

A webhook is an address OwnCMS calls when entries of a site change, for
example to rebuild a static website after something was published.
Administrators of a site add them in the site's **Settings**, under
**Webhooks** (or with the tools for [[AI programs|AI-programs]], or the API
below `/api/sites/<site>/webhooks`).

## Adding one

| Setting | Meaning |
|---------|---------|
| Name | what it is for, such as "Rebuild the website"; shown in the list and the activity log |
| Address | the `https://` address that gets a `POST` for every event |
| Events | which changes are sent: published, unpublished, archived, deleted (to the bin), restored (from the bin) |
| Content types | all of them, or only entries of some |
| On | turned off, nothing is sent until it is turned on again (a test event still works) |
| Extra headers | up to 10 headers sent with every call, for receivers that want a key, such as `Authorization: Bearer <token>` (see [below](#calling-a-deploy-hook)) |

When the webhook is added, OwnCMS shows its **secret** once. Give it to the
program that receives the calls; it uses it to check that a call really
comes from OwnCMS. If it is lost, make a new secret on the webhook's page:
the old one stops working at once.

Only addresses on the public internet are called, never ones on the
server itself or in its network (`localhost`, `10.…`, `192.168.…` and
the like), also when a name leads there. Redirects are not followed.

## What is sent

A `POST` with a JSON body:

```json
{
  "id": "06h4ym8a0ys61q70ckkngzj3ag",
  "event": "entry.publish",
  "at": "2026-12-07T07:04:00Z",
  "site": "blog",
  "entry": {
    "id": "06h4ym8a0ys61q70ckkngzj3a8",
    "type": "post",
    "slug": "hello-world",
    "title": "Hello world",
    "published_at": "2026-12-07T07:04:00Z"
  }
}
```

| Field | Meaning |
|-------|---------|
| `id` | the event; the same when a delivery is sent again, so a receiver can skip events it already handled |
| `event` | `entry.publish`, `entry.unpublish`, `entry.archive`, `entry.delete`, `entry.restore`, or `test` |
| `at` | when it happened |
| `site` | the site's short name |
| `entry` | the entry: id, content type, short name, title, when it was last published (`null` if never); missing in a test event |

The values of the entry are not sent: read them through the
[[read API|Reading-Content]] if needed.

Headers:

| Header | Meaning |
|--------|---------|
| `X-Owncms-Event` | the event, as in the body |
| `X-Owncms-Delivery` | this delivery; a delivery sent again has a new one |
| `X-Owncms-Signature` | `t=<unix time>,v1=<signature>`, see below |
| `Content-Type` | `application/json` |
| `User-Agent` | `OwnCMS/<version>` |

plus the webhook's extra headers.

## Extra headers

A receiver that wants a key with every call, such as a deploy hook of a
hosting service, gets it as an extra header. Each has a name (`Authorization`,
`X-Api-Key`, …) and a value. Values are sealed with the data directory's
`secret.key` like the webhook's secret and never shown again, not in the
API, to AI programs or in the activity log; only the names are. To change a
value, enter the new one; a header whose value field is left empty keeps
its saved value. The headers OwnCMS sets itself (the ones above, `Host`,
`Content-Length` and the like) cannot be chosen.

### Calling a deploy hook

To rebuild a website hosted on Coolify after something was published, use
its deploy webhook (in Coolify: the resource's **Webhooks**, and an API token
with the right to deploy under **Keys & Tokens**):

| Setting | Value |
|---------|-------|
| Address | `https://<your Coolify>/api/v1/deploy?uuid=<resource uuid>&force=false` |
| Extra header | name `Authorization`, value `Bearer <API token>` |

Other services that start a build with a `POST` to an address and a key in a
header work the same way.

## Checking that a call comes from OwnCMS

`v1` is the HMAC-SHA256, as lowercase hex, of the text `<t>.<body>` (the
unix time from `t`, a dot, and the body exactly as received), with the
webhook's secret as the key. Compute it yourself, compare it in constant
time, and refuse calls whose `t` is more than a few minutes old.

Node.js:

```js
import crypto from 'node:crypto'

function fromOwnCMS(secret, header, rawBody) {
  const parts = Object.fromEntries(header.split(',').map((p) => p.split('=')))
  const expected = crypto.createHmac('sha256', secret).update(`${parts.t}.${rawBody}`).digest('hex')
  const fresh = Math.abs(Date.now() / 1000 - Number(parts.t)) < 300
  return fresh && parts.v1?.length === expected.length &&
    crypto.timingSafeEqual(Buffer.from(parts.v1), Buffer.from(expected))
}
```

Python:

```python
import hashlib, hmac, time

def from_owncms(secret: str, header: str, raw_body: bytes) -> bool:
    parts = dict(p.split("=", 1) for p in header.split(","))
    expected = hmac.new(secret.encode(), parts["t"].encode() + b"." + raw_body, hashlib.sha256).hexdigest()
    return abs(time.time() - int(parts["t"])) < 300 and hmac.compare_digest(expected, parts.get("v1", ""))
```

## Deliveries, retries and sending again

A delivery counts as arrived when the receiver answers with a `2xx` status
within 10 seconds. Otherwise it is tried again after 1 minute, 5 minutes,
30 minutes, 2 hours and 12 hours, then given up. Events are recorded
together with the change of the entry, so none is lost when OwnCMS
restarts; one waiting for a retry is sent after the restart. Deliveries to
one webhook are sent in the order they happened, but a retried one can
arrive after newer ones.

The webhook's page shows its last 50 deliveries: the event, when, whether
it arrived, the status code, how long it took and the start of the answer.
**Send again** sends one again at once, with the same body and event id
(one that was waiting for a retry then stops). **Send test event** sends an
event `test` right away, also while the webhook is turned off.

## Trying it out locally

To let webhooks call a program on your own machine while trying them out,
start OwnCMS with `-webhooks-allow-private` (see [[Reference|Reference]]):
it then also calls `localhost`, addresses in the local network and plain
`http://` addresses. Never use it in production.
The form for a webhook's address says so while it is on.

As an environment variable it is `OWNCMS_WEBHOOKS_ALLOW_PRIVATE=true`. With
the compose file for [[Docker|Docker]], add it to the `owncms` service, for
example in a `docker-compose.override.yml` next to it (Compose reads that
file by itself; if `.env` sets `COMPOSE_FILE`, add it there):

```yaml
services:
  owncms:
    environment:
      OWNCMS_WEBHOOKS_ALLOW_PRIVATE: "true"
```

Then `docker compose up -d`. From inside the container, the computer it
runs on is not `localhost`: with Docker Desktop use
`http://host.docker.internal:<port>/…`, or put the receiving program into
the same Compose project and call it by its service name.
