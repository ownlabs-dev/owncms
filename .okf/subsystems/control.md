---
type: Subsystem
title: Control
description: internal/control, the single place of OwnCMS's operations, with sign-in, tokens and the activity log.
tags: [control, permissions]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: control-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/control.go
    title: internal/control/control.go
  - id: signin-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/signin.go
    title: internal/control/signin.go
---

# What it holds

`control.Service` is made once in `owncms serve` with the store, the
secret key and the version. Every exported method takes an `Actor` (except
sign-in itself) and returns a `control.Error` with a kind (`NotFound`,
`Invalid`, `Conflict`, `Forbidden`, `Unauthenticated`, `Throttled`,
`TooLarge`, `Internal`) and a message meant for people and AI programs.[^control-go]

`Run` does the background work: today removing ended sessions and old
attempt counters every hour.

# Sign-in

sesam with its password plugin on the same store, without its HTTP handler.
See [Sign-in with sesam](/decisions/sesam-sign-in.md) and
[People, roles, the setup code and access tokens](/concepts/people-and-tokens.md).[^signin-go]

# Activity log

`record` writes who did what to what; failures are only logged. Changes of
content will be recorded as revisions as well (see
[Content model](/concepts/content-model.md)).

[^control-go]: internal/control/control.go
[^signin-go]: internal/control/signin.go
