---
type: Architecture
title: Component map
description: One entry per top-level package and folder, with what it owns and the rule it must keep.
tags: [architecture]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T18:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/owncms/blob/main/AGENTS.md
    title: AGENTS.md, Layout
---

| Path | Owns | Rule |
|------|------|------|
| `cmd/owncms` | commands `serve`, `version`, `admin reset-password`; flags with `OWNCMS_*`; the data directory and its lock; routing of the listener | no logic of its own beyond wiring |
| `internal/control` | every operation, permission checks, sign-in with sesam, tokens, activity log, media (with the depot store it is given) | the only place that decides who may do what |
| `internal/store` | rows in ablage repositories, SQLite or Postgres | schema = row structs, only additive; no joins |
| `internal/store/storetest` | stores for tests on every database | tests of store and control use `Each` |
| `internal/api` | the administration API below `/api/`: cookie, CSRF header, trusted proxies, tokens | translates only |
| `internal/mcp` | `/api/mcp` for AI programs, access tokens only | translates only; errors as readable sentences |
| `internal/content` | the read API at `/content/<site>/` for websites: JSON, Markdown, `llms.txt`, ETags | translates only; never reads cookies |
| `internal/webui` | the embedded administration at `/admin/` | serves files; reserved paths answer 404 |
| `internal/timeouts` | time limits of the HTTP server | |
| `web/` | the web interface (React, Vite, ui-sdk) | see `web/AGENTS.md` |
| `.okf/` | this bundle | changes with the code it describes |

[^agents]

[^agents]: AGENTS.md, Layout
