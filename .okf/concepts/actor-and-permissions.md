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
  - id: sites-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/sites.go
    title: internal/control/sites.go
---

# The actor

`control.Actor` is who performs an operation: the person's id and address,
their role, whether it is a read-only token, and how they came in
(`session`, `token`, `system`). Front doors get one from
`SessionActor` (the cookie) or `TokenActor` (an access token); the zero
Actor may do nothing.[^actor-go]

An actor works on all sites (`AllSites`) or only on some: `seesSite`
answers for one site, `visibleSites` lists them for queries. A site the
actor may not see answers "not found", never "forbidden", so its existence
does not leak.[^sites-go]

# The checks

| Check | Passes for |
|-------|------------|
| `needAuth` | anyone signed in, with a session or a token |
| `needAdmin` | admins, not with a read-only token |
| `needAdminRead` | admins, also with a read-only token |
| `needInstanceAdmin` | admins of all sites, not read-only: adding and deleting sites, later people and settings |
| `needInstanceRead` | admins of all sites, also read-only: the activity log, which names every site |
| `needSession` | a person signed in with a password, never a token: managing tokens and people, the password |

Operations on something of a site first find the site through
`Service.site`, which answers "not found" for sites the actor may not see,
and only then check the role. Checks for editors' work on entries come with
step 3 of the [roadmap](/roadmap.md).

# Rule

Permissions are checked only in `internal/control`. A new front door (the
read API, webhooks) calls the same operations and adds no checks of its own.
See [Access tokens act with their person's rights](/decisions/tokens-act-as-person.md).

[^actor-go]: internal/control/actor.go
[^sites-go]: internal/control/sites.go
