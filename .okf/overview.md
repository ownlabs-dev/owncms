---
type: Project Overview
title: OwnCMS at a glance
description: What OwnCMS is, how it runs, what it is built from, and where to start reading this bundle.
resource: https://github.com/ownlabs-dev/owncms
tags: [overview, architecture]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
stale_after: 2027-03-01
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/owncms/blob/main/AGENTS.md
    title: AGENTS.md (layout, rules, workflow)
  - id: serve-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/cmd/owncms/serve.go
    title: cmd/owncms/serve.go
---

# Overview

OwnCMS is a content management system built for AI programs first, written
in Go as the module `github.com/ownlabs-dev/owncms` and licensed AGPL-3.0.
People and AI programs work on the same content with the same rights: every
operation is defined once in `internal/control`, and the web interface, the
HTTP API and the MCP endpoint only translate to it.[^agents]

It is built like OwnMail, the mail server of the same organisation: one
binary, one process, the data in a database next to a data directory, the
web interface embedded, and the same libraries (ablage, sesam, panzerschrank,
depot). See [Built on the OwnMail pattern](/decisions/ownmail-pattern.md).

# One process

`owncms serve` is one binary and one process:[^serve-go]

| Part | Package | Role |
|------|---------|------|
| control | `internal/control` | every operation and every permission check; sign-in through sesam; the activity log |
| store | `internal/store` | the data in ablage repositories on SQLite (`<data>/owncms.db`) or Postgres (`-database`) |
| API | `internal/api` | the administration API below `/api/`, with the session cookie or an access token |
| MCP | `internal/mcp` | the endpoint for AI programs at `/api/mcp`, access tokens only |
| web interface | `internal/webui`, `web/` | the administration at `/admin/`; `/` leads there |

OwnCMS is headless at first: sites are built elsewhere and read their
content through an API. See [Headless first](/decisions/headless-first.md).

# Where to read next

* [Roadmap of version 1](/roadmap.md): what exists and what comes next.
* [Components](/architecture/components.md) and [Request flow](/architecture/request-flow.md).
* [Actor and permission checks](/concepts/actor-and-permissions.md) and [People, roles and access tokens](/concepts/people-and-tokens.md).
* [Content model](/concepts/content-model.md): sites, content types, entries and revisions as planned.
* [Conventions](/conventions/index.md) and [Decisions](/decisions/index.md).

[^agents]: AGENTS.md (layout, rules, workflow)
[^serve-go]: cmd/owncms/serve.go
