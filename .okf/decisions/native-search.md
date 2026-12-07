---
type: Decision
title: Native search per database
description: Full-text search uses FTS5 on SQLite and tsvector on Postgres behind a small interface in OwnCMS, with no extra service.
tags: [decision, search]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
sources:
  - id: store-search-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/store/search.go
    title: internal/store/search.go
---

# Decision

Search is an interface in OwnCMS with two implementations: SQLite's FTS5 and
Postgres's `tsvector`/`tsquery`. No separate search service, no embedded
index library.

# Why

Both databases search well enough for the content of a CMS, and an index in
the database stays consistent with the entries in the same transaction.

# Consequences

* Search is the one place with database-specific SQL; it is tested on both.
* As built (#12): the documents are an ordinary ablage table,
  `search_docs`, written in the entry's transaction through its
  repository, since ablage gives no raw SQL inside a transaction. The
  databases index it themselves: SQLite through triggers into an FTS5
  table, Postgres through a generated `tsvector` column. See
  [Search](/subsystems/search.md).
* Both use the same words (made in Go) and only prefix matching, no
  stemming per language (Postgres `simple` configuration), so the two find
  the same entries.[^store-search-go]

[^store-search-go]: internal/store/search.go
