---
type: Decision
title: Native search per database
description: Full-text search uses FTS5 on SQLite and tsvector on Postgres behind a small interface in OwnCMS, with no extra service.
tags: [decision, search]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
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
