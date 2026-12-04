---
type: Roadmap
title: Roadmap of version 1
description: The parts of version 1 in the order they are built, and what comes after.
tags: [roadmap, planning]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
status: draft
stale_after: 2027-02-01
---

# Version 1, in order

Each step is one pull request and updates this list.

| # | Step | State |
|---|------|-------|
| 1 | Scaffold: `owncms serve` on SQLite or Postgres, sign-in with sesam and the setup code, `control`/`api`/`mcp` with the actor, access tokens, activity log, web interface with sign-in, CI on both databases, this bundle | done |
| 2 | Sites (ablage tenant scopes), roles admin and editor limited to sites, managing people, two-factor sign-in | next |
| 3 | Content types with a field schema, entries with languages, draft and published version, revisions with diff and undo | |
| 4 | MCP tools generated per content type, the public read API with preview tokens, `llms.txt` and Markdown per entry | |
| 5 | Media on depot | |
| 6 | Full-text search: FTS5 on SQLite, tsvector on Postgres | |
| 7 | Webhooks on publish, unpublish and delete | |
| 8 | Docker image, compose file, backups and updates as in OwnMail | |

# After version 1

* OwnCMS renders sites itself (templates), with domains set up through dnsprovider.
* Mails (invitations, review requests) once bote is published in the organisation.
* OAuth sign-in for AI programs (sesam's oauthserver), so claude.ai and others connect without a token.

See [Content model](/concepts/content-model.md) and the [decisions](/decisions/index.md) behind each step.
