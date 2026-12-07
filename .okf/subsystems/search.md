---
type: Subsystem
title: Search
description: Full-text search over entries, per language and for drafts and published values apart, kept in search_docs in the entry's transaction; FTS5 on SQLite, a tsvector with a GIN index on Postgres, Go in the memory store.
tags: [search, store, sqlite, postgres, read-api, mcp]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
sources:
  - id: store-search-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/store/search.go
    title: internal/store/search.go
  - id: control-search-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/search.go
    title: internal/control/search.go
  - id: control-search-test-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/search_test.go
    title: internal/control/search_test.go
  - id: wiki
    resource: https://github.com/ownlabs-dev/owncms/wiki/Search
    title: wiki Search
---

# What it is

Entries of a site are found by the words of their title (the first text
field) and of their text, markdown (as plain text) and list fields, also
inside blocks. The design follows
[Native search per database](/decisions/native-search.md); the user's view
is the wiki page Search.[^wiki]

# The index

`internal/control` decides what an entry is found by (`searchDocs`): per
language of the site, for the draft and for the published values, a
`store.SearchDoc` with title and body. A language without values of its
own gets those of the default language, as the read API shows them. It
passes the documents with every write of the entry (`store.Entry.Search`,
not a column), and the store replaces the entry's rows of `search_docs` in
the same transaction (`writeSearch`): none while the entry is archived or
in the bin, published ones only while it is published.[^control-search-go]
[^store-search-go]

Every write path sets `Search`: create, update, publish, unpublish,
archive, revert, restore, and a content type's new schema (fitted entries
and all others of the type, `UpdateContentTypeAndEntries`). Moving to the
bin deletes the rows; purging, deleting a content type or a site removes
them with the entry (`entry_id` references `entries` with cascade). A
site's new languages re-index its entries (`indexSite`, outside the
site's transaction). At start, an empty index over existing entries is
built (`buildSearchIndex`), so instances from before search find their
content.

Rows hold the **words**, not the text: `store.SearchTerms` (NFD, accents
dropped, lowercase, letters, marks and digits only, words over 64 runes
left out) makes them, and the same function splits a query, so every
database sees the same words. Snippets are cut from the entry's values in
Go, not by the database.

# Per database

The one place with SQL of OwnCMS's own, all of it in
`internal/store/search.go`, run on the `*sql.DB` beside ablage.
`search_docs` itself is an ordinary ablage table, written through the
repository in the entry's transaction; what each database adds is created
by `prepareSearch` after `Migrate`:

* **SQLite**: a contentless FTS5 table `search_fts(title, body)` (rowid =
  `search_docs.num`, a random unique number, so `VACUUM` renumbering rows
  cannot break it; prefixes 2 and 3 indexed) kept by triggers on
  `search_docs`; filled from `search_docs` when it is created. Queries are
  each word quoted with `*`, ranked by `bm25` with the title weighted 10.
* **Postgres**: a generated column `doc tsvector` (configuration
  `simple`, title weight A, body B) with the GIN index
  `search_docs_doc_gin`. Queries are `to_tsquery('simple', 'w1:* & w2:*')`
  ranked by `ts_rank`; `websearch_to_tsquery` and `plainto_tsquery` have
  no prefixes.
* **Memory** (tests): the rows of the site matched in Go.

Query terms only ever contain letters, marks and digits (`cleanTerms`), so
nothing a person or AI program types can become an operator. Every
database finds the same entries: every word, each also as the start of a
longer word. The store takes up to 1,000 matching documents, keeps the
best per entry, puts entries whose title has every word first, then by
rank, and pages in Go.[^store-search-go]

# Who sees what

`Service.Search` (administration API `GET /api/sites/{site}/search`, MCP
tool `search`) needs an actor who sees the site, read-only tokens
included, and searches drafts by default or published values.
`Service.ContentSearch` (`/content/<site>/search`) goes through the
reader of the [Read API](/subsystems/read-api.md): published values, a
preview key the drafts. The same cases run on memory, SQLite and Postgres
(`storetest.Each`).[^control-search-test-go]

# Limits

Words are matched as written (no stemming per language): a German or
English site gets no word roots. Words inside compound words are not found.
`total` counts at most 1,000 entries.

[^store-search-go]: internal/store/search.go
[^control-search-go]: internal/control/search.go
[^control-search-test-go]: internal/control/search_test.go
[^wiki]: wiki Search
