---
type: Subsystem
title: Store
description: The data in typed ablage repositories on SQLite or Postgres, with sesam's tables in the same store.
tags: [store, database]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T09:00:00Z }
sources:
  - id: store-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/store/store.go
    title: internal/store/store.go
  - id: repos-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/store/repos.go
    title: internal/store/repos.go
---

# Opening

`OpenSQLite` creates `<data>/owncms.db` with mode 0600, WAL, foreign keys
and immediate transactions, and one connection. `OpenPostgres` connects to
the URL from `-database` with up to 10 connections. Both migrate at start;
`New` takes any ablage store (memory in tests).[^store-go]

# Tables

| Table | Rows |
|-------|------|
| `users` | people who sign in: address, role, `sites_only`, `password_change`, their sesam user |
| `tokens` | access tokens as SHA-256, access, expiry, last use |
| `activity` | the activity log, numbered by `seq` |
| `sites` | key (unique), name, languages, default language, public, `keep_revisions`; `version` against overwriting |
| `content_types` | per site (unique `site_id`, `key`): name, description, the schema as JSON, `version`; goes with the site |
| `entries` | per content type (unique `type_id`, `slug` among those not deleted): draft and published values as JSON, archived, who created and changed it, `deleted_at` for the bin (soft delete), `version`; goes with the type and the site |
| `revisions` | per entry (unique `entry_id`, `number`): slug, draft and published values, archived, action, reason, by, at; written in the transaction of every change; goes with the entry |
| `user_sites` | the sites of a user with `sites_only`; goes with the user and with the site |
| `backup_targets`, `backup_runs`, `backup_keys` | places for backups (secrets sealed), the newest 100 runs of each, the recovery key (one row); see [Backups](/subsystems/backups.md) |
| `auth_*` | sesam's: users, sessions, accounts, verifications, attempt counters |

[^repos-go]

# Dump and load

`Store.Dump` writes every table declared on the store (OwnCMS's, sesam's
and its plugins', remembered by the store's `catalogStore`) from one
snapshot; `Store.Load` reads such a dump into an empty database. They are
the database part of a backup of Postgres ([Backup format](/concepts/backup-format.md)).

# Rules

Schema changes are changes to the row structs; ablage only adds tables,
fields and indexes. No joins: batch-load related rows. Inside a transaction
only the repositories bound to it are used. The one exception to
ablage-only is [Search](/subsystems/search.md): an FTS5 table and
triggers on SQLite, a generated column and a GIN index on Postgres. See
[SQLite and Postgres from the start](/decisions/sqlite-and-postgres.md).

[^store-go]: internal/store/store.go
[^repos-go]: internal/store/repos.go
