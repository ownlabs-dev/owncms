---
type: Convention
title: Testing and "done means tested"
description: What has to run before a change counts as done, on which databases, and what CI runs.
tags: [testing, process]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/owncms/blob/main/AGENTS.md
    title: AGENTS.md, Commands
  - id: storetest
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/store/storetest/storetest.go
    title: internal/store/storetest
  - id: http-test
    resource: https://github.com/ownlabs-dev/owncms/blob/main/cmd/owncms/http_test.go
    title: cmd/owncms/http_test.go
---

# Commands

```sh
make test                      # go vet + go test (memory and SQLite)
make postgres test-postgres    # also on Postgres in Docker; make postgres-stop afterwards
cd web && npm ci && npm run lint && npm test -- --run && npm run build
make build                     # web build, then bin/owncms with -tags webui
uv run .claude/skills/okf-validate/scripts/okf_validate.py .okf --strict
```

[^agents]

# Every database

Tests of the store and of `internal/control` run once per database with
`storetest.Each`: memory and SQLite always, Postgres when
`OWNCMS_TEST_POSTGRES` names a server the tests may create databases on.
Each test gets its own database. CI sets it, so a change that works on one
database only fails there.[^storetest]

`cmd/owncms/http_test.go` goes through the whole front door (setup, session
cookie and CSRF header, an access token on the API and on MCP) on every
database.[^http-test]

# Done means tested

Run what you touched. For UI changes run `bin/owncms serve` locally (see
CONTRIBUTING.md) and click through the flow in a browser, light and dark,
desktop and 375 px. Say explicitly what could not be tested end to end.[^agents]

# Habits

* Permission tests use the actor: what a session, a write token, a read
  token and the zero actor may do.
* Parsers of untrusted input and code over content get fuzz tests: the
  schema parser (`FuzzParse`) and the comparison of texts (`FuzzLines`)
  run in CI; Markdown and uploads will when they come.

[^agents]: AGENTS.md, Commands
[^storetest]: internal/store/storetest
[^http-test]: cmd/owncms/http_test.go
