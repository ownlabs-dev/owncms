---
type: Subsystem
title: Updates
description: Looking for new releases, the Updates page, and installing them with the update container or a deploy hook, going back if the new version does not start.
tags: [updates, docker, releases, security]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T12:00:00Z }
sources:
  - id: updates-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/updates/updates.go
    title: internal/updates
  - id: updater-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/updater/updater.go
    title: internal/updater
  - id: control-updates
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/updates.go
    title: internal/control/updates.go
  - id: e2e
    resource: https://github.com/ownlabs-dev/owncms/blob/main/scripts/update-e2e-test.sh
    title: scripts/update-e2e-test.sh
  - id: wiki
    resource: https://github.com/ownlabs-dev/owncms/wiki/Updates
    title: wiki Updates
---

# How it works

Copied from OwnMail and adapted ([OwnMail pattern](/decisions/ownmail-pattern.md)).

* **Release list** (`internal/updates`): only releases of
  `ownlabs-dev/owncms`, only the image `ghcr.io/ownlabs-dev/owncms` pinned by
  the digest the release notes name (`Image: …@sha256:…`, written by the
  release workflow, see [Image and releases](/subsystems/image-and-releases.md)).
  Both are constants; a build with the tag `e2etest` may take them from
  `OWNCMS_E2E_*` for the end-to-end test. Versions compare as X.Y.Z;
  anything else (`dev`, `edge-…`, pre-releases) is a development build and
  is never offered updates.[^updates-go]
* **OwnCMS** (`internal/control/updates.go`) asks every 6 hours (first after
  a minute, the answer kept in `update_settings`), unless `-update-check=false`
  or turned off on the page. Three ways to install: the update container
  (`-updates-dir` shared with it: a request file, a status file, a
  heartbeat), a deploy hook (POST with a bearer token sealed under
  `owncms:update-hook-token`, only to the site it was saved for, no
  redirects), or by hand. Everything is for admins of all sites signed in
  with a password (`needSession` + `needInstanceAdmin`); access tokens
  neither read nor change it, so there are no MCP tools. Starting an update
  and changing the way are in the activity log (`update.start`,
  `update.settings`), never the token or the hook's path.[^control-updates]
* **The update container** (`owncms updater`, `internal/updater`) has the
  Docker socket, runs read-only without capabilities on its own network,
  checks the release itself, replaces only the container labelled
  `dev.owncms.updatable=<its id>`, creates the new one with the same
  settings, waits for the health check and goes back to the old container
  if it is not healthy; the moving tag (`latest`, `X`, `X.Y`) is pointed at
  the new image so `docker compose up` keeps it.[^updater-go]
* **Tests**: unit tests of versions, the release list and the image line,
  the updater's decisions against a fake Docker, the engine client against
  a fake socket, and the control layer on every database; the end-to-end
  test builds two `e2etest` images, pushes them to a local registry, serves
  a fake release list and runs `docker-compose.yml` with the update
  container: a release that never becomes healthy goes back, a good one
  replaces the container and keeps the data (workflow `update-e2e`).[^e2e]

User docs: the wiki page Updates.[^wiki]

[^updates-go]: internal/updates
[^updater-go]: internal/updater
[^control-updates]: internal/control/updates.go
[^e2e]: scripts/update-e2e-test.sh
[^wiki]: wiki Updates
