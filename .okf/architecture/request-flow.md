---
type: Architecture
title: Request flow
description: How a request of the web interface, a script or an AI program reaches internal/control and comes back.
tags: [architecture, http]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: serve-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/cmd/owncms/serve.go
    title: cmd/owncms/serve.go (handler)
---

# One listener

`-listen` (`:8080`, plain HTTP behind a reverse proxy) routes:[^serve-go]

| Path | Handler | Who |
|------|---------|-----|
| `/api/mcp` | `internal/mcp` | AI programs with an access token |
| `/api/...` | `internal/api` | the web interface (cookie + `X-Owncms-Request`), scripts (token) |
| `/admin/...` | `internal/webui` | browsers |
| `/` | redirect to `/admin/` | |

# A change, end to end

1. The front door authenticates: cookie → `SessionActor`, bearer token →
   `TokenActor`. A token that does not work is answered 401, never treated
   as nobody.
2. It decodes the request and calls one method of `control.Service` with
   the actor.
3. `internal/control` checks the actor, validates, writes through the store
   and records the activity.
4. The front door encodes the answer; a `control.Error` becomes an HTTP
   status or an MCP tool error with its message, internal errors are logged
   and answered generically.

[^serve-go]: cmd/owncms/serve.go (handler)
