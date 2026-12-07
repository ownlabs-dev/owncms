---
type: Subsystem
title: Image and releases
description: The container image ghcr.io/ownlabs-dev/owncms, the compose files with Caddy and Postgres, the systemd unit, and releases made by hand with the version computed from Conventional Commits.
tags: [docker, releases, deployment, ci]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T18:00:00Z }
sources:
  - id: dockerfile
    resource: https://github.com/ownlabs-dev/owncms/blob/main/Dockerfile
    title: Dockerfile
  - id: compose
    resource: https://github.com/ownlabs-dev/owncms/blob/main/docker-compose.yml
    title: docker-compose.yml and docker-compose.postgres.yml
  - id: image-yml
    resource: https://github.com/ownlabs-dev/owncms/blob/main/.github/workflows/image.yml
    title: .github/workflows/image.yml
  - id: release-yml
    resource: https://github.com/ownlabs-dev/owncms/blob/main/.github/workflows/release.yml
    title: .github/workflows/release.yml
  - id: next-version
    resource: https://github.com/ownlabs-dev/owncms/blob/main/scripts/next-version.sh
    title: scripts/next-version.sh
  - id: unit
    resource: https://github.com/ownlabs-dev/owncms/blob/main/deploy/owncms.service
    title: deploy/owncms.service
  - id: wiki
    resource: https://github.com/ownlabs-dev/owncms/wiki/Releases
    title: wiki Docker, systemd and Releases
---

# How it works

Copied from OwnMail and adapted ([OwnMail pattern](/decisions/ownmail-pattern.md)).

* **Dockerfile.** Three stages: the web interface with Node, the binary
  with Go (`CGO_ENABLED=0`, tags `webui nodynamic`, cross-compiled on the
  build machine, possible since the image encoders need no cgo, see
  [Images without cgo](/decisions/images-without-cgo.md)), and an Alpine
  runtime with `ca-certificates` and `tzdata`. OwnCMS runs as user 10001
  without capabilities; `/data` (mode 0700) holds `owncms.db`,
  `secret.key`, `media/` and `tmp/`. Port 8080, health check on
  `/api/setup`. Base images are pinned by digest.[^dockerfile]
* **Compose.** `docker-compose.yml` runs OwnCMS behind Caddy (HTTPS with
  Let's Encrypt, or Caddy's internal authority with `CADDY_TLS=internal`)
  on a network where Caddy has a fixed address, the only trusted proxy;
  `OWNCMS_URL` comes from `OWNCMS_DOMAIN` unless `.env` sets it (needed
  with an `HTTPS_PORT` other than 443; Caddy's redirect from port 80
  always leads to 443, which is documented rather than configured). `docker-compose.postgres.yml`
  adds Postgres and sets `OWNCMS_DATABASE`.[^compose]
* **Image tags** (`image.yml`): `edge` from every push to `main`
  (version `edge-<commit>`), `X.Y.Z`, `X.Y`, `X`, `latest` from a release.
  Pull requests that touch the image build it for amd64 and run
  `scripts/image-test.sh` (setup code, upload with WebP and AVIF variants,
  restart on the same volume).[^image-yml]
* **Releases** (`release.yml`) are started by hand from `main`, `dry-run`
  by default. `scripts/next-version.sh` computes the version from the
  commits since the last `vX.Y.Z` (feat minor, fix/perf patch, `!` or
  `BREAKING CHANGE:` major, first release 0.1.0) and writes the notes. In
  `release` mode the image is pushed first, then the release is created
  with its tag; its notes end with `Image: ghcr.io/ownlabs-dev/owncms@sha256:…`.
  Before both modes, `upgrade.yml` (`scripts/upgrade-test.sh`) proves the
  update from the previous release: data written through the API of the
  previous image, checked by the new build on the same volume (skipped
  before the first release). Agents never run it.[^release-yml] [^next-version]
* **systemd.** `deploy/owncms.service` runs the binary as user `owncms`
  with its data in `/var/lib/owncms`, listening on `127.0.0.1:8080` for a
  reverse proxy, settings in `/etc/owncms/owncms.env`. It leaves out
  `MemoryDenyWriteExecute`, since the AVIF encoder compiles WebAssembly at
  run time.[^unit]

# Not taken over from OwnMail

The MCP Registry listing (`mcp-registry.yml`, `server.json`) is not part
of OwnCMS yet. The update proof is a shell script against the API instead
of OwnMail's Go test package (`internal/upgradetest`), and there are no
backups to restore in it yet. No low ports and no certificates of its own:
Caddy terminates HTTPS.

User docs: the wiki pages Docker, systemd and Releases.[^wiki]

[^dockerfile]: Dockerfile
[^compose]: docker-compose.yml and docker-compose.postgres.yml
[^image-yml]: .github/workflows/image.yml
[^release-yml]: .github/workflows/release.yml
[^next-version]: scripts/next-version.sh
[^unit]: deploy/owncms.service
[^wiki]: wiki Docker, systemd and Releases
