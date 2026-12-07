---
type: Concept
title: Stored-format names
description: Names that are part of stored data, cookies or clients' configuration and must never change once released.
tags: [compatibility, stored-format]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T19:00:00Z }
sources:
  - id: activity-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/store/activity.go
    title: internal/store/activity.go
  - id: api-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/api/api.go
    title: internal/api/api.go
  - id: updates-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/updates/files.go
    title: internal/updates/files.go
  - id: tokens-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/tokens.go
    title: internal/control/tokens.go
  - id: webhooks-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/webhooks.go
    title: internal/control/webhooks.go
---

# Frozen once released

| Name | Where | Breaks if changed |
|------|-------|-------------------|
| `ocm_` | prefix of access tokens | every token in use; secret scanners |
| `ocmr_`, `ocmp_` | prefixes of a site's read keys and preview keys | every key in use; secret scanners |
| blob names `sites/<site id>/<random>` in the media storage, variants `<blob>-w<width>.<ext>` and `<blob>-full.<ext>` | depot | media whose rows point at them; variants are made again |
| the variant parameters `w` and `format` and the widths in `imaging.Widths` | addresses of images in websites | images in published pages |
| `/content/<site>/…` (also `media/<id>/<name>`, `search` and the members of a medium object), its parameters (`lang`, `sort`, `limit`, `offset`, `filter.<field>`, `resolve`; `q` and `type` of `search`) and the JSON members of its answers | the read API | every website that reads content |
| the reserved content type keys `media` and `search` | addresses below `/content/<site>/` | a content type with that key would hide them |
| `search_fts`, its triggers `search_docs_fts_*`, the column `search_docs.doc` and the index `search_docs_doc_gin` | the database (search, made outside ablage) | the index is not found; SQLite fills a new `search_fts` from `search_docs` |
| the MCP tool `search` and its arguments | AI programs | programs that call it |
| `owncms_session`, `__Host-owncms_session` | session cookie | everyone is signed out |
| `X-Owncms-Request`, `X-Owncms-Build` | request and answer headers | the web interface and scripts |
| `password_change_required` | error code for programs | the web interface's step to choose a password |
| `owncms:sign-in:`, `owncms:setup:`, `owncms:change:` | keys of attempt counters | running limits start over |
| table and field names in `internal/store/repos.go` | the database | existing data (ablage only adds) |
| purpose strings of sealed secrets | panzerschrank | sealed values can no longer be opened |
| `affects_entries`, `password_change_required` and the other error codes | for programs | scripts and AI programs that react to them |
| `owncms:storage:<storage id>` | purpose of the sealed keys of a storage for media | the storage can no longer be reached |
| `owncms:webhook:<webhook id>` | purpose of the sealed secret of a webhook | the webhook can no longer sign; a new secret must be made |
| `owncms:webhook-headers:<webhook id>` | purpose of the sealed extra headers of a webhook (JSON list of `{"name", "value"}`) | the headers can no longer be sent; they must be entered again |
| `ocmw_` | prefix of webhook secrets | secret scanners |
| `X-Owncms-Event`, `X-Owncms-Delivery`, `X-Owncms-Signature` (`t=<unix>,v1=<hex HMAC-SHA256 of "<t>.<body>">`) | headers of webhook deliveries | every receiver that checks them |
| the webhook events (`entry.publish`, `entry.unpublish`, `entry.archive`, `entry.delete`, `entry.restore`, `test`) and the payload members (`id`, `event`, `at`, `site`, `entry` with `id`, `type`, `slug`, `title`, `published_at`) | webhook deliveries; the API and MCP tools of webhooks | every receiver and script that reads them |
| `owncms:backup-target:<id>`, `owncms:backup:recovery-key` | purposes of the sealed secrets of a place for backups and of the recovery key | the places and the backups can no longer be opened |
| `owncms:backup:command-line-recovery-key` | purpose of `backup-target.key` of `owncms backup` | the command line can no longer open its place |
| the backup format: `config`, `objects/`, `snapshots/`, `locks/`, the `ownpanel-backup/v1/…` strings, the parts `owncms.db`, `owncms-db.jsonl`, `secret.key`, `media`, the dump format `owncms-database-dump` | places for backups ([Backup format](/concepts/backup-format.md)) | every backup made before; changes need a design review |
| `backup-target.json` and its fields, `OWNCMS_BACKUP_*`, `backup-target.key`, `backup-cache/` | the command line's settings in the data directory | scripts and settings files |
| `owncms:update-hook-token` | purpose of the sealed token of the deploy hook (table `update_settings`) | the saved token can no longer be opened |
| label `dev.owncms.updatable=<id>`, `OWNCMS_UPDATER_ID`, the files `request.json`, `status.json`, `updater.json` in the shared volume and their JSON members | the update container and OwnCMS of different versions | updates with the update container |
| the line `Image: ghcr.io/ownlabs-dev/owncms@sha256:…` in release notes, the tags `vX.Y.Z` | releases read by every running OwnCMS | servers stop offering or installing updates |
| `twofactor:<sesam user id>` | purpose of authenticator app secrets (sesam's) | two-factor sign-in stops working |
| `_pending` after the session cookie's name; `two_factor_required`, `invalid_code`, `sign_in_expired` | the waiting sign-in and its error codes | the sign-in screen |
| `token`, `user`, `site`, `storage` | `activity.target_kind`, and `target_kind` in the activity log's answer | entries no longer point to what they are about |

Purpose strings are added here when the first secret is sealed.[^api-go] [^tokens-go] [^webhooks-go] [^updates-go]

[^api-go]: internal/api/api.go
[^tokens-go]: internal/control/tokens.go
[^webhooks-go]: internal/control/webhooks.go
[^updates-go]: internal/updates/files.go
