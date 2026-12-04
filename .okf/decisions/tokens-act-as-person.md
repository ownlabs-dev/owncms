---
type: Decision
title: Access tokens act with their person's rights
description: An AI program with an access token can do exactly what its person can, narrowed only to reading with access read; there is no separate, weaker agent role.
tags: [decision, permissions, mcp]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
---

# Decision

An access token (`ocm_...`) acts as the person who made it, with their role
as it is at the time of the request. Access "read" narrows it to reading.
Every change made with it is recorded as "<person> via token <name>".
Tokens never manage tokens, people or passwords.

# Why

The same as in OwnMail: one set of rules is easier to understand and to
check than a second one for programs. Agentic first means programs are
first-class users, not untrusted ones; what keeps them in check is the
person's role, revisions with undo, and the record of who did what.

# Consequences

* Editors' tokens may publish, like editors.
* Revisions name the token, so a person sees which program changed what.
