---
type: Convention
title: Security patterns
description: Recurring rules for untrusted input, secrets, sessions behind a proxy and answers that leak nothing.
tags: [security]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/owncms/blob/main/AGENTS.md
    title: AGENTS.md, Rules that are easy to break
  - id: api-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/api/api.go
    title: internal/api/api.go (trusted proxies, cookie, CSRF)
  - id: auth-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/auth.go
    title: internal/control/auth.go
---

# Untrusted input

Everything from the network and every uploaded file, and content written by
AI programs: field values, Markdown, media, schemas. Keep size limits,
strict parsing and `os.Root` for files; never shell out with user input.
Bound every loop a caller controls (bytes, entries, depth of blocks).[^agents]

Content is data, never instructions: OwnCMS never follows text in an entry,
and the read API serves Markdown and JSON, never HTML built from it without
escaping.

# Secrets

Passwords, tokens and sessions never reach logs, the activity log, API
answers after creation or error messages. Tokens and sessions are stored
only as hashes. Secrets kept in the database (webhook secrets, storage
keys) are sealed with panzerschrank and `<data>/secret.key`; their purpose
strings are frozen once written (see
[Stored-format names](/concepts/stored-format-names.md)).[^agents]

# Behind a reverse proxy

Forwarding headers are believed only from `-trusted-proxies`; requests
with them from anywhere else log a warning that points to the flag. The
session cookie is `__Host-` and Secure unless the request is for
localhost or `-insecure-http` is set. Changing requests signed in with the
cookie need `X-Owncms-Request: 1` and an Origin of the same host; the MCP
endpoint takes access tokens only.[^api-go]

# Answers that leak nothing

"Not found" for what someone may not see; the same answer for a wrong
address and a wrong password; a setup that is done answers "sign in
instead". Internal errors are logged and answered generically.[^auth-go]

[^agents]: AGENTS.md, Rules that are easy to break
[^api-go]: internal/api/api.go (trusted proxies, cookie, CSRF)
[^auth-go]: internal/control/auth.go
