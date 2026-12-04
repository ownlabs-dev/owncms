---
type: Convention
title: Git and pull requests
description: Conventional Commits, merge commits into protected main, pinned actions, releases by hand, and the public-repository rules.
tags: [git, process, ci]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/owncms/blob/main/AGENTS.md
    title: AGENTS.md, Git
  - id: ci-yml
    resource: https://github.com/ownlabs-dev/owncms/blob/main/.github/workflows/ci.yml
    title: .github/workflows/ci.yml
  - id: commits-yml
    resource: https://github.com/ownlabs-dev/owncms/blob/main/.github/workflows/commits.yml
    title: .github/workflows/commits.yml
---

# Commits and merging

* `main` is protected: pull requests only, merged with a **merge commit**.
* Conventional Commits for every commit and PR title (`feat`, `fix`,
  `docs`, `build`, `ci`, `chore`, `refactor`, `test`, `perf`, optional
  scope and `!`); `commits.yml` checks them.[^agents] [^commits-yml]

# CI

`ci.yml` runs `go` (gofmt, vet, `go test -race` on memory, SQLite and a
Postgres service), `web` (lint, test, build, then a Go build with
`-tags webui`) and `okf` (the bundle validator with `--strict`).[^ci-yml]

# Dependencies and actions

New dependencies need a good reason; prefer the standard library and the
organisation's libraries. GitHub Actions are pinned to commit SHAs with a
version comment.[^agents]

# Releases

Releases are made by hand, as in OwnMail (a workflow from `main`, dry run
first, the version computed from the commits). Agents never push `v*` tags
or publish releases. The release workflow and the image come with step 8 of
the [roadmap](/roadmap.md).

# Public repository

No names of people, customers or private projects, no internal ids or local
paths, no security findings that are not fixed yet.[^agents]

[^agents]: AGENTS.md, Git
[^ci-yml]: .github/workflows/ci.yml
[^commits-yml]: .github/workflows/commits.yml
