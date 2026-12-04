---
type: Decision
title: Text as Markdown, components as typed blocks
description: Running text is stored as Markdown; structured parts of a page are typed block fields with their own schema.
tags: [decision, content-model]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
---

# Decision

Rich text fields hold Markdown. Components such as a hero, a call to action
or a gallery are **block fields**: an ordered list of blocks whose types the
content type allows, each with its own fields.

# Why

Models write Markdown reliably and diffs of it are readable for people
reviewing a revision. Typed blocks keep layouts structured without inventing
a Markdown dialect or storing a rich-text JSON tree that is hard to diff.

# Consequences

* The editor in the web interface is a form generated from the schema, a
  Markdown editor with preview, and a sortable list of blocks.
