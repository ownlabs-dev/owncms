---
type: Decision
title: Sign-in with sesam
description: People sign in through sesam (users, sessions, attempt counters in auth_* tables); OwnCMS keeps its own cookie, request checks, attempt limits and permission checks.
tags: [decision, sign-in]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
---

# Decision

sesam keeps users, password hashes, sessions and attempt counters in its
`auth_*` tables in the same ablage store as OwnCMS's data. A row in
`users` (email, role) points at its sesam user. OwnCMS calls sesam's Go API
and does not mount its HTTP handler: the cookie (`__Host-owncms_session`),
the CSRF header (`X-Owncms-Request`), the same-origin check and the limits
per client are OwnCMS's, as in OwnMail.

# Why

The same code signs people in to OwnMail; its limits never lock out someone
who knows their password because of a shared client address.

# Consequences

* Two-factor sign-in is sesam's `twofactor` plugin, OAuth for AI programs its
  `oauthserver` plugin, both added in `internal/control/signin.go`.
