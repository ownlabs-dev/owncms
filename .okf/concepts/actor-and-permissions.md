---
type: Concept
title: Actor and permission checks
description: Every operation takes the acting Actor and checks it in internal/control; the API and MCP only translate.
tags: [permissions, control]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: actor-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/actor.go
    title: internal/control/actor.go
---

# The actor

`control.Actor` is who performs an operation: the person's id and address,
their role, whether it is a read-only token, and how they came in
(`session`, `token`, `system`). Front doors get one from
`SessionActor` (the cookie) or `TokenActor` (an access token); the zero
Actor may do nothing.[^actor-go]

# The checks

| Check | Passes for |
|-------|------------|
| `needAuth` | anyone signed in, with a session or a token |
| `needAdmin` | admins, not with a read-only token |
| `needAdminRead` | admins, also with a read-only token |
| `needSession` | a person signed in with a password, never a token: managing tokens and people, the password |

Checks for editors and for sites come with step 2 of the
[roadmap](/roadmap.md): an actor limited to some sites gets "not found" for
the others.

# Rule

Permissions are checked only in `internal/control`. A new front door (the
read API, webhooks) calls the same operations and adds no checks of its own.
See [Access tokens act with their person's rights](/decisions/tokens-act-as-person.md).

[^actor-go]: internal/control/actor.go
