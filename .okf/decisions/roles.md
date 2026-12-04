---
type: Decision
title: "Two roles: admin and editor"
description: "Admins manage sites, content types, people and settings; editors write and publish entries and media; both can be limited to some sites."
tags: [decision, permissions]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
---

# Decision

People have one of two roles:

| Role | May |
|------|-----|
| admin | everything: sites, content types, people, webhooks, settings, and all content |
| editor | entries and media: write, publish, unpublish, revert |

Both can be limited to some sites (from step 2); other sites then answer
"not found", as other domains do for OwnMail's admins of some domains.

# Why

Two roles cover the teams OwnCMS is meant for, and keep the permission
checks in `internal/control` simple. A separate author role without the
right to publish can be added when a review workflow is needed.
