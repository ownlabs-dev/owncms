---
type: Decision
title: SQLite and Postgres from the start
description: OwnCMS runs on SQLite in the data directory or on Postgres, chosen with -database; CI tests both.
tags: [decision, store]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
---

# Decision

`-database` empty keeps the data in `<data>/owncms.db` (SQLite);
a `postgres://` URL keeps it in Postgres. Both are supported from the first
version, and every test of the store and of `internal/control` runs on
memory, SQLite and Postgres (`internal/store/storetest`).

# Why

SQLite keeps a small installation to one binary and one directory, as with
OwnMail. Larger installations and hosted platforms want Postgres. ablage and
sesam support both, so the cost is testing, not code.

# Consequences

* Only ablage queries, no SQL of OwnCMS's own, except where a database
  feature is the point (full-text search, see
  [Native search per database](/decisions/native-search.md)).
* On SQLite the store has one connection; on Postgres transactions may run
  side by side, so code that numbers rows retries on a duplicate (the
  activity log does).
* One process per database: background work assumes it runs once.
