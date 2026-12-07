---
type: Subsystem
title: Endpoint for AI programs
description: The MCP endpoint at /api/mcp, stateless, access tokens only, tools on top of internal/control.
tags: [mcp, ai]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T18:00:00Z }
sources:
  - id: handler-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/mcp/handler.go
    title: internal/mcp/handler.go
  - id: server-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/mcp/server.go
    title: internal/mcp/server.go
---

# How it works

Streamable HTTP, stateless and with JSON answers: every request carries its
own token, so there is no session to take over. Browsers' cross-site
requests are refused; the session cookie is never accepted.[^handler-go]

Each tool is registered with `add`, which hands the authenticated actor to
the handler and turns a `control.Error` into a tool error with its message;
internal errors are logged and reported as "Something went wrong on the
server." Entries are named by id or `<type>/<slug>`; a reference
without "/" that is no id (often a bare slug) is answered with how to name
an entry (`entryRefNotFound` in `internal/control/entries.go`).

# A server per request

`Handler` builds an MCP server for every request (stateless anyway): the
fixed tools, and for a caller who may write, the tools per content type of
every site they see (`typed.go`): `create_<site>_<type>` and
`update_<site>_<type>` with the type's JSON Schema as input. The names are
unambiguous because site keys have no `_` and type keys no `-`; names
over 64 characters are left out. A changed type is in the tools at the
next request; there is no list-changed notice, since there are no
sessions. Building a server with four types costs about 9 ms (measured in
`typed_test.go`).

# Tools

| Tool | Does |
|------|------|
| `whoami` | the person, role, whether the token only reads, the version |
| `list_activity` | the activity log, admins of all sites only |
| `list_sites`, `describe_site` | the sites the person may work on, with their settings and version |
| `create_site`, `delete_site` | admins of all sites; deleting repeats the name in `confirm` |
| `update_site` | admins who see the site; takes the `version` it was read at |
| `list_content_types`, `describe_content_type` | everyone who sees the site; `describe_content_type` adds the entry's JSON Schema, `describe_site` lists the types |
| `list_entries`, `get_entry`, `create_entry`, `update_entry`, `publish_entry`, `unpublish_entry`, `archive_entry`, `delete_entry`, `restore_entry` | admins and editors who see the site; every change needs a `reason`; values as the entry schema says |
| `search` | everyone who sees the site, read-only tokens too; drafts by default, `status: published` for what visitors read (see [Search](/subsystems/search.md)) |
| `list_revisions`, `diff_revisions`, `revert_entry` | an entry's history; reverting needs a writer and a `reason` |
| `create_content_type`, `update_content_type`, `delete_content_type` | admins who see the site; the schema goes in as an object, `update` replaces it whole |

The read API for sites comes with step 4 of the [roadmap](/roadmap.md).[^server-go]

[^handler-go]: internal/mcp/handler.go
[^server-go]: internal/mcp/server.go
