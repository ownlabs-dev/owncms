---
type: Subsystem
title: Web interface
description: The administration at /admin/, a React app embedded in the binary with the build tag webui.
tags: [web, ui]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T18:00:00Z }
sources:
  - id: web-agents
    resource: https://github.com/ownlabs-dev/owncms/blob/main/web/AGENTS.md
    title: web/AGENTS.md
  - id: handler-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/webui/handler.go
    title: internal/webui/handler.go
---

# Serving

`web/` builds into `internal/webui/dist`; `go build -tags webui` embeds it.
`internal/webui` serves `admin/index.html` for every address below
`/admin`, the files below `/assets/` with a long cache, and redirects
`/` to `/admin/`. Without the tag "/" answers a short note. The
Content Security Policy allows only OwnCMS's own scripts and styles.[^handler-go]

# The app

React, Vite and ui-sdk, taken over from OwnMail's web interface: shared API
client and data loading, modules listed in a registry and loaded on demand,
sign-in and setup screens, access tokens and the activity log. The start page
(`src/app/start/`) says how AI assistants connect, what OwnCMS does, with
links to the areas and the wiki, and what comes later (the roadmap's "After
version 1"); keep it in step with the roadmap. Sizes are written only with
`formatSize` from `src/shared/format/`.

The sidebar is a rail of tiles ("All sites", "Add site" for admins of
all sites, one tile per site with its initials and a colour from its id)
in front of a column with the selected tile's pages, like OwnMail's rail
of domains; on a phone both sit in a drawer. Which tile and rows are
current is decided in `src/app/sidebar/selection.ts`. Areas marked
`allSitesOnly` (the activity log) are only shown to admins of all sites.

Content (`src/modules/sites/content/`): a site's column lists its content
types; the type editor (fields with the options that fit their kind, block
types), entry lists by status, the entry editor generated from the fields
(language switcher, references picked from entries, blocks as cards,
server problems placed at their field), and the history with comparison and
going back. Formatted text is previewed by a renderer of a Markdown subset
that builds React elements (`markdownParse.tsx`, `markdown.tsx`): no HTML
from content is ever inserted, links only for http, https and mailto. Its rules are
in `web/AGENTS.md`.[^web-agents]

# Mark

The mark follows the OwnLabs logo system: OwnMail's rounded square with its
round cut-out, holding a page with two blocks of content. Colours anthracite
`#141820` and warm white `#F7F7F2`; the name in Manrope ExtraBold (800),
served locally, with `letter-spacing: -0.03em`. The files are
`docs/images/owncms-icon-*.svg` and `owncms-logo-*.svg`, `web/public/favicon.svg`
(follows the system's theme), `favicon.ico` and `apple-touch-icon.png`;
`Brand.tsx` draws the same shapes in the text colour.

[^web-agents]: web/AGENTS.md
[^handler-go]: internal/webui/handler.go
