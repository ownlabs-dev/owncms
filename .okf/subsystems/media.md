---
type: Subsystem
title: Media
description: Images and files of a site, content in a depot.Store (media/ in the data directory), checked by their content, used by medium fields, delivered by the read API.
tags: [media, depot, uploads]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T18:00:00Z }
sources:
  - id: media-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/media.go
    title: internal/control/media.go
  - id: mediatypes-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/mediatypes.go
    title: internal/control/mediatypes.go
  - id: fetch-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/fetch.go
    title: internal/control/fetch.go
  - id: wiki
    resource: https://github.com/ownlabs-dev/owncms/wiki/Media
    title: wiki Media
---

# How it works

A medium is a row in `media` (name, type, size, image size, SHA-256,
alternative text per language as JSON, the blob's name) and its content in
the media storage, a `depot.Store` handed to `control.Config.Media`:
`local` on `<data>/media` for now; S3 and SFTP come with the storage
settings (#11, second part).[^media-go] The user's view: the wiki page
Media.[^wiki]

An upload is spooled to `<data>/tmp` (emptied at start) under the size
limit (`-max-upload`, 50 MB) while its hash is computed; then its type is
found in its first 4 KB — never from the name or a claimed type, except to
tell apart what looks the same inside (CSV and text, office documents and
ZIP, SVG and other XML). HTML and executables are refused. Image sizes come
from the header (stdlib decoders, a WebP and an SVG reader of our
own).[^mediatypes-go] Then the blob is stored under
`sites/<site id>/<random>` and the row created; if the row fails, the blob
is removed. The content of a medium never changes.

# Rules

* Medium fields may only hold media of the entry's site (`checkRefs`).
* A medium used by an entry's draft or published values, also in the bin,
  cannot be deleted; the error names the entries (a scan of the site's
  entries of types with medium fields).
* Deleting a site removes its blobs after its rows.
* Fetching from an address (AI programs): http and https only, every
  address connected to must be on the public internet (checked in the
  dialer, so redirects and DNS tricks are covered), time limits, the upload
  limit.[^fetch-go]
* Delivery (`/content/<site>/media/<id>/<name>`, and `/api/…/file` for the
  administration) uses `http.ServeContent` over ranges of the blob, the
  hash as ETag, a year of caching (immutable) and a CSP with `sandbox`, so
  nothing in a medium runs — not even a script in an SVG. Office files and
  ZIP are downloads.
* The content type key `media` is reserved for the read API's path.

[^media-go]: internal/control/media.go
[^mediatypes-go]: internal/control/mediatypes.go
[^fetch-go]: internal/control/fetch.go
[^wiki]: wiki Media
