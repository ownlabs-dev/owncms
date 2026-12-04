---
type: Decision
title: Built on the OwnMail pattern
description: OwnCMS takes OwnMail's architecture (one process, control/api/mcp with an actor, embedded web interface) and copies the parts it needs instead of sharing a library with it.
tags: [decision, architecture]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
---

# Decision

OwnCMS is built like OwnMail: one binary and one process, every operation and
permission check in `internal/control`, the HTTP API and the MCP endpoint
as thin front doors, the web interface embedded with the build tag `webui`,
sign-in through sesam, data in ablage repositories, secrets sealed with
panzerschrank.

Code that both need (the API's cookie and proxy handling, the web interface
handler, the time limits of the HTTP server, the MCP tool helper, later
backups and updates) is **copied from OwnMail and adapted**, not moved into a
shared library yet.

# Why

The pattern is proven in OwnMail, including its security review. Only the
libraries that already exist in the organisation are reused as dependencies:
ablage, sesam, panzerschrank, depot and dnsprovider. Extracting a shared kit
now would mean designing its interface from one user; once both programs
have the same code for a while, what is really shared is visible.

# Consequences

* A fix in a copied part is checked for the other program too.
* bote, the library for sending messages, is not published in the
  organisation yet, so version 1 sends no mail (invitations go by link).
