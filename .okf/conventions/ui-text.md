---
type: Convention
title: UI text
description: UI text describes the effect for the person, never the technology; light and dark, desktop and 375 px.
tags: [ui, text, web]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/owncms/blob/main/AGENTS.md
    title: AGENTS.md, UI text rule
  - id: web-agents
    resource: https://github.com/ownlabs-dev/owncms/blob/main/web/AGENTS.md
    title: web/AGENTS.md, Rules
---

# Rule

Text shown to people describes what happens for them, never the technology:
no library, protocol or implementation names in labels, titles, hints or
messages ("Simplify names", not "Slugify"; "Changes", not "JSON Patch"). The
rule covers server messages that reach the screen too.[^web-agents] [^agents]

Messages from `internal/control` are read by people **and** by AI programs
(the MCP endpoint passes them on as they are): they say what is wrong and
what to do instead, naming the field and, where it matters, the language.

# Also

* Light and dark (follows the system), desktop and 375 px wide.
* Passwords and tokens are never written to browser storage or logs.[^web-agents]

[^web-agents]: web/AGENTS.md, Rules
[^agents]: AGENTS.md, UI text rule
