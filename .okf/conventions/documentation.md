---
type: Convention
title: Documentation
description: User docs live in docs/ and change in the same PR as the behaviour; this bundle changes with the rules it describes.
tags: [docs, process]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/owncms/blob/main/AGENTS.md
    title: AGENTS.md, Documentation and Project knowledge
  - id: skills-readme
    resource: https://github.com/ownlabs-dev/owncms/blob/main/.claude/skills/README.md
    title: .claude/skills/README.md
---

# Rules

* User documentation lives in `docs/` (index in `docs/README.md`). Update
  the page that covers a behaviour in the same PR as the behaviour.
* `README.md` is the front page: what OwnCMS does and does not do yet, a
  quick start, links. Building, testing and a local start are in
  `CONTRIBUTING.md`, reporting vulnerabilities in `SECURITY.md`.
* Rules for agents are in `AGENTS.md` and `web/AGENTS.md`; this bundle
  summarises them and the reasons behind them and links back. Where they
  disagree, the code and `AGENTS.md` win; fix the bundle.[^agents]
* A PR that changes a rule, decision, stored format or subsystem updates the
  matching concept here in the same PR (new `generated` date, `sources`, a
  dated line in `log.md`). Retired concepts get `status: deprecated`, not
  deleted. Planned work is marked `status: draft` and says so.[^agents]
* The skills `okf`, `okf-validate` and `okf-visualize` in
  `.claude/skills/` write, check and draw the bundle; CI runs the validator
  with `--strict` (job `okf`).[^skills-readme]

[^agents]: AGENTS.md, Documentation and Project knowledge
[^skills-readme]: .claude/skills/README.md
