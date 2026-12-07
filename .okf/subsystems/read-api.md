---
type: Subsystem
title: Read API for websites
description: internal/content at /content/<site>/, published content as JSON, Markdown per entry and llms.txt, read keys and preview keys, ETags.
tags: [read-api, delivery, headless]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
sources:
  - id: content-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/content/content.go
    title: internal/content/content.go
  - id: markdown-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/content/markdown.go
    title: internal/content/markdown.go
  - id: control-content-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/content.go
    title: internal/control/content.go
  - id: contentkeys-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/contentkeys.go
    title: internal/control/contentkeys.go
  - id: wiki
    resource: https://github.com/ownlabs-dev/owncms/wiki/Reading-Content
    title: wiki Reading content
---

# What it is

The delivery side of [Headless first](/decisions/headless-first.md):
websites, their build steps and AI programs read a site's content below
`/content/<site>/` — the site with its content types, lists of entries
(filters, sort, pages, references resolved on request), one entry as JSON
or Markdown, and an `llms.txt` per site.[^content-go] The user's view of it
is the wiki page Reading content.[^wiki]

# Who reads what

Who may read is decided in `internal/control` (`Service.reader`), not in
the handler, like every other permission.[^control-content-go] There is no
`Actor`: readers are not people.

* No key: only when the site is `public`; what is published.
* A read key (`ocmr_…`): what is published, also on a site that is not
  public.
* A preview key (`ocmp_…`): the drafts too, with `status` and
  `updated_at`.

Never shown: entries in the bin (they keep their published values so a
restore brings them back as they were), archived entries, and who wrote
anything. Keys belong to a site (table `content_keys`, only the SHA-256
stored, shown once), are made and revoked by admins who see the site —
also with a write token, since a key reads no more than the token
already does — and are kept when their maker leaves.[^contentkeys-go]

# Translating

`internal/content` only parses parameters (unknown ones are refused),
calls `control.Content*` and encodes. Lists filter by field values in Go
after paging through the entries (values are JSON), so filters are bounded
to content types with 10,000 entries; `/content/<site>/search` (see
[Search](/subsystems/search.md)) is the way for more: it takes `q`, `type`,
`lang`, `limit`, `offset` and caches like a list.
Markdown puts short values in a front matter (JSON values, which are valid
YAML), long ones in the body under the field's label, references as links
to their Markdown and blocks as sections.[^markdown-go]

Answers have an ETag over the body (304 on `If-None-Match`), `Cache-Control`
`public, max-age=60` without a key, `private` with a read key, `no-store`
for previews, `Vary: Authorization`, CORS for every origin (no cookies are
ever read here) and a CSP that allows nothing. Links in `llms.txt` and
Markdown use `-url`, else the request's host (checked to be a host name).
