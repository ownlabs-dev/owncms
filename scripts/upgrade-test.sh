#!/usr/bin/env bash
# Proves an update: the previous release gets data through its real
# interfaces (the first admin, a site, a content type, an image, a
# published entry that uses it, an access token), then the new build runs
# on the same data directory and checks all of it: sign-in with the
# password, the entry, the published content and an image variant through
# the read API, the access token. Needs Docker, curl, jq and python3.
#
#   docker build -t owncms:test .
#   scripts/upgrade-test.sh ghcr.io/ownlabs-dev/owncms:0.1.0 owncms:test
#
# Only parts of the API every release has are used. The container
# publishes its port on 127.0.0.1 only (UPGRADE_HTTP_PORT, a free one by
# default) and is removed at the end with its volume; its log is printed
# when something fails.
set -euo pipefail

old=${1:?usage: scripts/upgrade-test.sh OLD_IMAGE NEW_IMAGE}
new=${2:?usage: scripts/upgrade-test.sh OLD_IMAGE NEW_IMAGE}
run=$$
name=owncms-upgrade-$run
data=owncms-upgrade-data-$run
work=$(mktemp -d)
jar=$work/jar
password="upgrade test password $run"
base=

cleanup() {
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker volume rm -f "$data" >/dev/null 2>&1 || true
	rm -rf "$work"
}
trap cleanup EXIT

fail() {
	echo "upgrade test: $*" >&2
	echo "--- log of the running container" >&2
	docker logs "$name" 2>&1 | tail -n 80 >&2 || true
	exit 1
}

expect() { # what got want
	[ "$2" = "$3" ] || fail "$1: got '$2', want '$3'"
	echo "ok    $1 = $3"
}

# start IMAGE: runs OwnCMS on the volume and waits until it is healthy.
start() {
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker run -d --name "$name" -v "$data:/data" -e OWNCMS_UPDATE_CHECK=false \
		-p "127.0.0.1:${UPGRADE_HTTP_PORT:-}:8080" "$1" >/dev/null
	base=http://$(docker port "$name" 8080/tcp | head -n 1)
	for _ in $(seq 90); do
		[ "$(docker inspect -f '{{.State.Health.Status}}' "$name")" = healthy ] && return 0
		sleep 1
	done
	fail "$1 did not become healthy"
}

# stop: stops OwnCMS the way docker compose down does.
stop() {
	docker stop -t 40 "$name" >/dev/null
	docker rm "$name" >/dev/null
}

api() { # METHOD PATH [BODY]
	curl -sS --fail-with-body --max-time 60 -b "$jar" -c "$jar" -X "$1" -H 'X-Owncms-Request: 1' \
		-H 'Content-Type: application/json' ${3:+--data "$3"} "$base$2"
}

for tool in docker curl jq python3; do command -v "$tool" >/dev/null || fail "$tool is needed"; done
docker volume create "$data" >/dev/null

echo "--- previous release: $old"
start "$old"
code=$(docker logs "$name" 2>&1 | sed -n 's/.*setup_code=\([A-Z0-9-]*\).*/\1/p' | head -n 1)
[ -n "$code" ] || fail "no setup code in the log"
api POST /api/setup "$(jq -nc --arg c "$code" --arg p "$password" '{code: $c, email: "admin@example.com", password: $p}')" >/dev/null ||
	fail "setup failed"
api POST /api/sites '{"key": "blog", "name": "Blog", "public": true}' >/dev/null || fail "creating the site failed"
api POST /api/sites/blog/types '{"key": "post", "name": "Post", "schema": {"fields": [
	{"key": "title", "kind": "text", "required": true}, {"key": "photo", "kind": "medium"}]}}' >/dev/null ||
	fail "creating the content type failed"
python3 - "$work/photo.png" <<'EOF'
import struct, sys, zlib
w, h = 800, 400
rows = b"".join(b"\x00" + bytes(v for x in range(w) for v in (x * 255 // w, y * 255 // h, 128)) for y in range(h))
def chunk(t, d):
    return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xffffffff)
open(sys.argv[1], "wb").write(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b""))
EOF
medium=$(curl -sS --fail-with-body -b "$jar" -c "$jar" -H 'X-Owncms-Request: 1' \
	-F "file=@$work/photo.png;type=image/png" "$base/api/sites/blog/media" | jq -r .id) || fail "the upload failed"
api POST /api/sites/blog/types/post/entries "$(jq -nc --arg m "$medium" \
	'{slug: "hello", values: {title: "Hello", photo: $m}, publish: true, reason: "upgrade test"}')" >/dev/null ||
	fail "creating the entry failed"
token=$(api POST /api/tokens '{"name": "upgrade test", "access": "write"}' | jq -r .token) || fail "making a token failed"
[ -n "$token" ] && [ "$token" != null ] || fail "no access token secret"
stop

echo "--- new build: $new"
rm -f "$jar"
start "$new"
api POST /api/session "$(jq -nc --arg p "$password" '{email: "admin@example.com", password: $p}')" >/dev/null ||
	fail "sign-in with the password failed"
expect "site" "$(api GET /api/sites/blog | jq -r .name)" Blog
expect "entry" "$(api GET /api/sites/blog/types/post/entries | jq -r '[.. | objects | select(.slug? == "hello")] | length > 0')" true
expect "published title" "$(curl -fsS "$base/content/blog/post/hello" | jq -r '.. | objects | .title? // empty' | head -n 1)" Hello
expect "image variant" "$(curl -fsS -o /dev/null -w '%{content_type}' "$base/content/blog/media/$medium/photo.png?w=320&format=webp")" image/webp
expect "access token" "$(curl -fsS -H "Authorization: Bearer $token" "$base/api/sites/blog" | jq -r .key)" blog
stop

echo "upgrade test passed: $old -> $new"
