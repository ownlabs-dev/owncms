---
type: Subsystem
title: Schemas of content types
description: internal/schema, the fields of a content type, checking schemas and entry values, and the JSON Schema for AI programs; no database.
tags: [content-model, schema, mcp]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T14:00:00Z }
sources:
  - id: schema-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/schema/schema.go
    title: internal/schema/schema.go
  - id: values-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/schema/values.go
    title: internal/schema/values.go
  - id: jsonschema-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/schema/jsonschema.go
    title: internal/schema/jsonschema.go
---

# What it does

| Function | Does |
|---|---|
| `Parse` | reads a schema from JSON, refusing unknown members (a misspelt option is an error), and checks it |
| `Schema.Check` | keys, reserved keys, options that fit the kind, ranges, choices, allowed block types; fills in labels from keys |
| `Schema.Values` | checks an entry's values and returns them cleaned up; `Check.Complete` requires the required fields (in the default language) |
| `Schema.JSONSchema` | the JSON Schema (draft 2020-12) of an entry's values for the site's languages, with labels and help as descriptions |

It knows nothing about sites or the database; `internal/control` checks what
needs it (that reference fields name existing content types, later that
referenced entries exist).[^schema-go]

# Shape of values

A translatable field holds an object with one value per language; any other
field its value directly. Blocks are `{"type", "fields"}`. Fields of
blocks are never translatable on their own, and blocks hold no blocks, so
the depth of values is bounded. Problems name the field and the language
("field \"title\" (de) needs a value") because AI programs read them.[^values-go]

# Limits

256 KB per schema, 100 fields, 50 block types, 500 choices, texts up to
10 000 characters (Markdown 500 000), lists up to 1 000 items, 500 blocks.
`FuzzParse` checks that whatever parses also checks, makes a JSON Schema
and takes empty values; CI fuzzes it for 30 seconds.[^jsonschema-go]

See [Content types are defined by people and AI programs](/decisions/free-content-types.md)
and [Text as Markdown, components as typed blocks](/decisions/markdown-and-blocks.md).

[^schema-go]: internal/schema/schema.go
[^values-go]: internal/schema/values.go
[^jsonschema-go]: internal/schema/jsonschema.go
