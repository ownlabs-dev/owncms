# syntax=docker/dockerfile:1
#
# OwnCMS as one container: the administration, its API, the endpoint for
# AI programs and the read API for websites.
#
#   docker build -t owncms .
#   docker run -d -v owncms-data:/data -p 127.0.0.1:8080:8080 owncms
#   docker logs <container> 2>&1 | grep setup_code
#
# Build stages run on the build machine and cross-compile (the image
# encoders need no cgo, see .okf/decisions/images-without-cgo.md), so a
# multi-arch build only emulates the few commands of the last stage.

# Raise together: GO_IMAGE with the go line in go.mod (CI tests with that
# Go), NODE_IMAGE's major version with the Node LTS that ci.yml tests with.
ARG GO_IMAGE=golang:1.26-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab
ARG NODE_IMAGE=node:26-alpine@sha256:6bd9ab43c0ec0190ca7b2d193906cb8b7edf6e7f4afa43ddeccd6452710bffb5
ARG RUNTIME_IMAGE=alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf

# --- web interface ---------------------------------------------------------------
FROM --platform=$BUILDPLATFORM ${NODE_IMAGE} AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./web/
RUN --mount=type=cache,target=/root/.npm cd web && npm ci --no-audit --no-fund
COPY web/ ./web/
# vite writes to ../internal/webui/dist (admin/index.html, assets/).
RUN mkdir -p internal/webui && cd web && npm run build && \
    test -f ../internal/webui/dist/admin/index.html

# --- binary -------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS build
ARG TARGETOS TARGETARCH
ARG VERSION=dev
# Extra Go build tags. Only for end-to-end tests (e2etest lets the update
# check and the update container use a fake release list and registry);
# releases are built without.
ARG GO_TAGS=
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=web /src/internal/webui/dist/ internal/webui/dist/
# webui embeds the web interface; nodynamic keeps the WebP and AVIF
# encoders from ever loading a system library.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    echo "building owncms ${VERSION} for ${TARGETOS}/${TARGETARCH} ${GO_TAGS:+(extra tags: $GO_TAGS)}" && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
        go build -trimpath -tags "webui nodynamic${GO_TAGS:+ $GO_TAGS}" -ldflags "-s -w -X main.version=${VERSION}" \
        -o /out/owncms ./cmd/owncms

# --- runtime ------------------------------------------------------------------------
FROM ${RUNTIME_IMAGE}
ARG VERSION=dev
ARG REVISION=
LABEL org.opencontainers.image.title="OwnCMS" \
      org.opencontainers.image.description="Content management system built for AI programs first: web interface, API and MCP endpoint in one process" \
      org.opencontainers.image.source="https://github.com/ownlabs-dev/owncms" \
      org.opencontainers.image.url="https://github.com/ownlabs-dev/owncms" \
      org.opencontainers.image.licenses="AGPL-3.0-only" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"

# ca-certificates: storages on S3 and SFTP, the release list; tzdata: TZ.
# /data holds owncms.db (unless OWNCMS_DATABASE names Postgres),
# secret.key, media/ and tmp/; it belongs to OwnCMS's user, mode 0700.
# /updates is the volume OwnCMS shares with the update container
# (docker-compose.yml): OwnCMS's user owns it, group root with setgid, so
# the update container's root reaches it without any capability.
COPY --from=build /out/owncms /usr/local/bin/owncms
RUN set -e; \
    apk add --no-cache ca-certificates tzdata; \
    addgroup -S -g 10001 owncms; \
    adduser -S -D -H -u 10001 -G owncms -h /data -s /sbin/nologin owncms; \
    mkdir -p /data /updates; chown owncms:owncms /data; chmod 0700 /data; \
    chown owncms:root /updates; chmod 2770 /updates

ENV OWNCMS_DATA=/data
VOLUME /data
# Web interface, APIs and the endpoint for AI programs, plain HTTP for the
# reverse proxy in front.
EXPOSE 8080
USER 10001:10001
# Checks the web listener (port from OWNCMS_LISTEN, default 8080).
# start-interval: checked every 5 s while starting, so an update knows
# soon whether the new version runs.
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --start-interval=5s --retries=3 \
    CMD wget -q -O /dev/null "http://127.0.0.1:$(l=${OWNCMS_LISTEN:-:8080}; echo ${l##*:})/api/setup" || exit 1
ENTRYPOINT ["/usr/local/bin/owncms"]
CMD ["serve"]
