---
type: Subsystem
title: Control
description: internal/control, the single place of OwnCMS's operations, with sign-in, tokens and the activity log.
tags: [control, permissions]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T09:00:00Z }
sources:
  - id: activity-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/store/activity.go
    title: internal/store/activity.go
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

`Run` does the background work: removing ended sessions and old attempt
counters every hour, emptying the bin, sending webhooks (see
[Webhooks](/subsystems/webhooks.md)) and running due backups when
`Config.DataDir` is set ([Backups](/subsystems/backups.md)).

# Sign-in

sesam with its password plugin on the same store, without its HTTP handler.
See [Sign-in with sesam](/decisions/sesam-sign-in.md) and
[People, roles, the setup code and access tokens](/concepts/people-and-tokens.md).[^signin-go]

# Activity log

`record` writes who did what to what; failures are only logged. Changes of
content will be recorded as revisions as well (see
[Content model](/concepts/content-model.md)).

Entries about something with a page of its own (an access token, a person,
a site, a storage) are written with `recordAbout`, which also keeps the
thing's kind and id (`target_kind`, `target_id`). When the log is read,
`Activities` checks for the page of entries which of those still exist, one
query per kind and no joins, and answers `target_kind` only for those; access
tokens count only when they are the reader's own, since nobody sees another
person's tokens. The web interface links an entry's name only when
`target_kind` is there, so nothing points to what was deleted or removed.
Entries written before the ids were kept have none and link nowhere.[^activity-go]

[^control-go]: internal/control/control.go
[^activity-go]: internal/store/activity.go
[^signin-go]: internal/control/signin.go
