---
type: Decision
title: Content types are defined by people and AI programs
description: "Content types are not built in: each site defines its own with a field schema, and OwnCMS generates MCP tools per type from it."
tags: [decision, content-model, mcp]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
---

# Decision

There are no built-in page or post types. Admins (and AI programs with an
admin's token) define content types per site, each with a schema of fields.
From the schema OwnCMS derives the validation of entries and an MCP tool per
type (`create_<type>`, `update_<type>`) whose input is the type's JSON
Schema.

# Why

An AI program writes correct content when the tool tells it exactly which
fields exist and what they accept. Fixed types would force every site into
the same shape and leave the model to guess.

# Consequences

* When a type changes, connected programs are told that the list of tools
  changed.
* Validation errors name the field and language, in sentences a model can
  act on. See [Content model](/concepts/content-model.md).
