---
type: Convention
title: Documentation
description: User docs live in wiki/ (copied to the GitHub wiki) and change in the same PR as the behaviour; this bundle changes with the rules it describes.
tags: [docs, process]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/owncms/blob/main/AGENTS.md
    title: AGENTS.md, Documentation and Project knowledge
  - id: wiki-yml
    resource: https://github.com/ownlabs-dev/owncms/blob/main/.github/workflows/wiki.yml
    title: .github/workflows/wiki.yml
  - id: skills-readme
    resource: https://github.com/ownlabs-dev/owncms/blob/main/.claude/skills/README.md
    title: .claude/skills/README.md
---

# Rules

* User documentation lives in `wiki/` (start page `Home.md`, navigation
  `_Sidebar.md`, `_Footer.md`), as in the organisation's libraries. The
  `wiki` workflow copies it to the GitHub wiki on every push to `main`;
  the wiki itself is never edited, it is replaced. Update the page that
  covers a behaviour in the same PR as the behaviour.[^wiki-yml]
* Links between wiki pages are `[[Title|Page-Name]]`; links into the
  repository are full URLs, since the wiki lives elsewhere. The web
  interface links to wiki pages through `guideHref()`.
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
[^wiki-yml]: .github/workflows/wiki.yml
