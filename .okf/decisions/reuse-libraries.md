---
type: Decision
title: Reuse the organisation's libraries, extract nothing yet
description: OwnCMS depends on ablage, sesam, panzerschrank, depot and dnsprovider; code shared with OwnMail is copied until it is clear what to extract.
tags: [decision, dependencies]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
---

# Decision

| Library | Use in OwnCMS |
|---------|---------------|
| ablage | all data; tenant scopes for sites; soft delete; optimistic concurrency against two writers overwriting each other |
| sesam | sign-in, sessions, later two-factor and OAuth for AI programs |
| panzerschrank | secrets in the database: webhook secrets, keys of storage targets |
| depot | media and backups on a local directory, S3-compatible storage, SFTP |
| dnsprovider | after version 1, for domains of rendered sites |

No new shared library is made for code OwnMail and OwnCMS have in common;
see [Built on the OwnMail pattern](/decisions/ownmail-pattern.md).
