---
type: Concept
title: People, roles, the setup code and access tokens
description: Who signs in, how the first admin is made, and how AI programs get access with an access token.
tags: [sign-in, tokens, permissions]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: auth-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/auth.go
    title: internal/control/auth.go
  - id: tokens-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/tokens.go
    title: internal/control/tokens.go
  - id: people-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/people.go
    title: internal/control/people.go
  - id: twofactor-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/twofactor.go
    title: internal/control/twofactor.go
  - id: users-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/store/users.go
    title: internal/store/users.go
---

# People

A person who signs in is a row in `users` (address, role `admin` or
`editor`) pointing at a sesam user, which holds the password hash and the
sessions. Sessions end after 3 days without use and after 30 days in any
case.[^auth-go] [^users-go]

# Managing people

Admins of all sites, signed in with a password, add people (address, a
password they pass on, role, all sites or some), change their role and
sites, set a new password and remove them (`internal/control/people.go`).
A password set by an admin sets `users.password_change`: until the person
chose their own, every operation but `Me` and `ChangePassword` answers
Forbidden with the code `password_change_required` (`pending` in
`actor.go`). Nobody changes their own role or removes themselves, and the
store keeps at least one admin of all sites in the same transaction as the
change (`keepInstanceAdmin`). Removing a person deletes their tokens
(cascade) and their sesam user, so sessions end at once. There are no MCP
tools for people.

# Two-factor sign-in

sesam's `twofactor` plugin (`internal/control/twofactor.go`): after the
password, `SignIn` returns `*TwoFactorRequired`; the API keeps the waiting
sign-in in a cookie named like the session cookie plus `_pending` and
answers 202 with the code `two_factor_required`; `SignInTwoFactor`
finishes it with a code from the app or a backup code (`invalid_code`,
`sign_in_expired`). Setting up, turning off and new backup codes need a
password session; access tokens are not affected. The app secrets are
sealed with `secret.key` under sesam's purpose `twofactor:<sesam user id>`.
Recovery: an admin of all sites setting a new password and
`owncms admin reset-password` turn it off.

# The setup code

While nobody can sign in, `owncms serve` prints a one-time setup code to
its log. The first admin is created at `/admin/` with that code, so a fresh
instance that is reachable from the internet cannot be taken over by whoever
finds it first. `owncms admin reset-password <email>` sets a new password on
the server's command line.[^auth-go]

# Attempt limits

Wrong passwords are counted per address and client (5 in 15 minutes), per
address (50) and per client (20, after which only wrong attempts are
refused), in sesam's counters, so they survive a restart.[^auth-go]

# Access tokens

`ocm_` and 43 random characters; only the SHA-256 is stored and the token
is shown once. A token acts as its person (see
[Access tokens act with their person's rights](/decisions/tokens-act-as-person.md)),
with access `write` or `read` and an optional expiry of 1 to 3650 days. It
works as `Authorization: Bearer` on `/api/...` and on `/api/mcp`. Tokens
are made and revoked only with a password session.[^tokens-go]

[^auth-go]: internal/control/auth.go
[^tokens-go]: internal/control/tokens.go
[^users-go]: internal/store/users.go
