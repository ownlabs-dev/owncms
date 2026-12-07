---
type: Subsystem
title: Media
description: Images and files of a site, content in the data directory or on S3/SFTP storages with sealed keys, checked by their content, used by medium fields, delivered by the read API with variants.
tags: [media, depot, uploads, images]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T09:00:00Z }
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
  - id: variants-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/variants.go
    title: internal/control/variants.go
  - id: storages-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/storages.go
    title: internal/control/storages.go
  - id: wiki
    resource: https://github.com/ownlabs-dev/owncms/wiki/Media
    title: wiki Media
---

# How it works

A medium is a row in `media` (name, type, size, image size, SHA-256,
alternative text per language as JSON, the blob's name, its storage) and
its content in a storage: the data directory (`local` on `<data>/media`,
`control.Config.Media`, storage id "") or a row of `storages` (S3 or SFTP,
#11 second part).[^media-go] The user's view: the wiki page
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

# Storages

`storages` rows hold a kind, the settings that are not secret (JSON) and
the secrets sealed with panzerschrank under the purpose
`owncms:storage:<id>` (the id is made before the row, `store.NewID`).
One row may be `current`: uploads go there, else to the data directory.
Every medium keeps its storage, so switching moves nothing; reads,
variants and deletes go to the medium's own storage, and deleting a site
removes `sites/<id>/` from every storage. A storage is only created or
changed after `probeStorage` wrote, read and deleted a blob there, and can
only be removed when it holds no media and is not current. Opened stores
are cached by id and version (`storeCache`; SFTP keeps a connection) and
closed when the service stops. The settings, their checks and opening
them are in `internal/target` (adapted from OwnMail's backup targets),
shared with the places for [Backups](/subsystems/backups.md), which do not
hold media on these storages. Only people signed in with a password who
administer all sites manage storages (`needSession`): they hold
credentials of other systems. Tests against MinIO and SFTP run with
depot's test services (CONTRIBUTING.md).[^storages-go]

# Variants of images

`?w=<width>&format=<auto|webp|avif|jpeg|png>` on a medium's address asks
for a variant (#32): a width from `imaging.Widths` (320 to 2560, never
above the original), the format asked for or, for `auto`, AVIF, then WebP
by the client's `Accept` (with `Vary: Accept`), else the image's own
format. `internal/imaging` decodes JPEG, PNG, WebP and AVIF up to 50
megapixels, turns JPEGs by their EXIF orientation, scales with CatmullRom
and encodes again, which drops all metadata; SVG and GIF are delivered as
they are. A variant is made the first time it is asked for, at most
`maxRenders` at once and each only once even when asked for at the same
moment, and kept as `<blob>-w<width>.<ext>` (`-full` without a width) next
to the original, so it goes with the medium (`removePrefix`). Its ETag is
the original's hash with that suffix. In the JSON of entries, images get a
`srcset` of the WebP widths. The encoders: [Images without
cgo](/decisions/images-without-cgo.md).

[^media-go]: internal/control/media.go
[^mediatypes-go]: internal/control/mediatypes.go
[^fetch-go]: internal/control/fetch.go
[^storages-go]: internal/control/storages.go
[^wiki]: wiki Media
