---
type: Roadmap
title: Roadmap of version 1
description: The parts of version 1 in the order they are built, and what comes after.
tags: [roadmap, planning]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T19:30:00Z }
status: draft
stale_after: 2027-02-01
---

# Version 1, in order

Each step is one or more pull requests and updates this list. Version 1 is the milestone v1.0.0, what comes after it v2.0.0.

| # | Step | State | Issues |
|---|------|-------|--------|
| 1 | Scaffold: `owncms serve` on SQLite or Postgres, sign-in with sesam and the setup code, `control`/`api`/`mcp` with the actor, access tokens, activity log, web interface with sign-in, CI on both databases, this bundle | done | [#1](https://github.com/ownlabs-dev/owncms/pull/1) |
| 2 | Sites (ablage tenant scopes), roles admin and editor limited to sites, managing people, two-factor sign-in | done | [#2](https://github.com/ownlabs-dev/owncms/issues/2), [#3](https://github.com/ownlabs-dev/owncms/issues/3), [#4](https://github.com/ownlabs-dev/owncms/issues/4) |
| 3 | Content types with a field schema, entries with languages, draft and published version, revisions with diff and undo, editing in the web interface | done | [#5](https://github.com/ownlabs-dev/owncms/issues/5), [#6](https://github.com/ownlabs-dev/owncms/issues/6), [#7](https://github.com/ownlabs-dev/owncms/issues/7), [#8](https://github.com/ownlabs-dev/owncms/issues/8) |
| 4 | MCP tools generated per content type, the public read API with preview tokens, `llms.txt` and Markdown per entry | done | [#9](https://github.com/ownlabs-dev/owncms/issues/9), [#10](https://github.com/ownlabs-dev/owncms/issues/10) |
| 5 | Media on depot | in progress: media in the data directory and images in web formats and sizes are done; storage on S3 or SFTP next | [#11](https://github.com/ownlabs-dev/owncms/issues/11), [#32](https://github.com/ownlabs-dev/owncms/issues/32) |
| 6 | Full-text search: FTS5 on SQLite, tsvector on Postgres | | [#12](https://github.com/ownlabs-dev/owncms/issues/12) |
| 7 | Webhooks on publish, unpublish and delete | | [#13](https://github.com/ownlabs-dev/owncms/issues/13) |
| 8 | Docker image, compose file, backups and updates as in OwnMail | | [#14](https://github.com/ownlabs-dev/owncms/issues/14), [#15](https://github.com/ownlabs-dev/owncms/issues/15), [#16](https://github.com/ownlabs-dev/owncms/issues/16) |

# After version 1

* OwnCMS renders sites itself (templates), with domains set up through dnsprovider ([#18](https://github.com/ownlabs-dev/owncms/issues/18)).
* Mails (invitations, review requests) once bote is published in the organisation ([#19](https://github.com/ownlabs-dev/owncms/issues/19)).
* OAuth sign-in for AI programs (sesam's oauthserver), so claude.ai and others connect without a token ([#20](https://github.com/ownlabs-dev/owncms/issues/20)).

See [Content model](/concepts/content-model.md) and the [decisions](/decisions/index.md) behind each step.
