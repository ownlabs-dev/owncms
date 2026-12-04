---
type: Decision
title: Headless first
description: OwnCMS first delivers content through an API and MCP with a preview; rendering sites itself comes after version 1.
tags: [decision, delivery]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
---

# Decision

Version 1 is headless: published content is read through a read API (JSON
and Markdown per entry, `llms.txt` per site), drafts through preview tokens,
and edited through the administration, its API and MCP. Rendering sites with
templates, and domains for them, come later.

# Why

Sites are built with many frameworks; an API serves all of them, and an AI
program that writes content needs the write side first. Rendering adds
templates, caching and domains, which are better added on a content model
that has settled.

# Consequences

* `internal/webui` serves only the administration; sites will get their own
  handler.
* Paths `/content`, `/mcp`, `/oauth` and `/.well-known` are reserved.
