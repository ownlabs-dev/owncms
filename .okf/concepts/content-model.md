---
type: Concept
title: Content model
description: Sites, content types with a field schema, entries per language with draft and published version, revisions, media and webhooks, as planned for version 1.
tags: [content-model, planned]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
status: draft
stale_after: 2027-02-01
---

# Planned, not built yet

This describes steps 2 to 7 of the [roadmap](/roadmap.md). It changes into
a description of the code as the steps are built. Built so far: sites
(`internal/control/sites.go`): key, name, languages with a default
language normalised as language tags ("de-CH"), public, a version against
overwriting changes. Content types (`internal/control/types.go`): key that
never changes, name, description, schema (see
[Schemas of content types](/subsystems/schema.md)); a type another one
refers to cannot be deleted. Entries (`internal/control/entries.go`): a slug
unique per content type (made from the title), draft and published values
kept apart (status draft, published, changed, archived, deleted), merging
changes field by field and language by language, a version against
overwriting, references checked against the site's entries and the
field's content types, a reason with every change, a bin for 30 days
(`runBinCleanup`). Changing a content type fits every entry's values to
the new schema (`schema.Prune`) and needs a confirmation (code
`affects_entries`) when values would be removed. Revisions
(`internal/control/revisions.go`): every change of an entry writes its
complete state with action, reason and actor in the same transaction
(`store.addRevision`); compare two revisions field by field with
`internal/diff` for texts; reverting is a new revision; a site may keep
only the newest N per entry (`sites.keep_revisions`).

# Parts

| Part | What it is |
|------|------------|
| site | name, languages with a default language, whether the read API is public; the tenant scope of everything below |
| content type | per site: a name and a schema of fields |
| field | text, Markdown, number, yes/no, date, choice, reference to an entry, medium, list, blocks; translatable or the same for all languages |
| block type | allowed in a block field, with fields of its own |
| entry | of a type: slug, state (draft, published, archived), values per language; the draft and the published version are kept apart, so a published page can be worked on |
| revision | the complete state on every save, with who (a person or "<person> via token <name>"), why and when; diff between any two, undo as a new revision |
| medium | a file on depot with alt text per language, size and type |
| webhook | per site, on publish, unpublish and delete, signed (HMAC) and retried |
| preview token | per site, reads drafts through the read API |

# For AI programs

* `describe_site` returns the content types with their schemas.
* `create_<type>` and `update_<type>` are generated from the schema;
  changing a type tells connected programs that the list of tools changed.
* Changes through MCP need a reason, which the revision keeps.
* Entries can be read as JSON or Markdown; `llms.txt` lists a site's content.

See [Content types are defined by people and AI programs](/decisions/free-content-types.md),
[Text as Markdown, components as typed blocks](/decisions/markdown-and-blocks.md)
and [Native search per database](/decisions/native-search.md).
