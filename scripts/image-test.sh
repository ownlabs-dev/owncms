#!/usr/bin/env bash
# Checks a built image the way a person uses it: starts it with a volume,
# creates the first admin with the setup code from the log, makes a site,
# uploads an image and reads it back as WebP and AVIF variants through the
# read API, then restarts the container and checks the data is still there.
# Needs Docker, curl and python3.
#
#   docker build -t owncms:test .
#   scripts/image-test.sh owncms:test [want-version]
#
# The container publishes its port on 127.0.0.1 only and is removed at the
# end with its volume; its log is printed when something fails.
set -euo pipefail

image=${1:?usage: scripts/image-test.sh IMAGE [VERSION]}
want_version=${2:-}
run=$$
name=owncms-image-test-$run
data=owncms-image-test-data-$run
work=$(mktemp -d)

cleanup() {
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker volume rm -f "$data" >/dev/null 2>&1 || true
	rm -rf "$work"
}
trap cleanup EXIT

fail() {
	echo "image test: $*" >&2
	echo "--- log of the container" >&2
	docker logs "$name" 2>&1 | tail -n 60 >&2 || true
	exit 1
}

if [ -n "$want_version" ]; then
	got=$(docker run --rm "$image" version)
	[ "$got" = "owncms $want_version" ] || fail "owncms version says '$got', want 'owncms $want_version'"
fi

start() {
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker run -d --name "$name" -v "$data:/data" -p 127.0.0.1::8080 "$image" >/dev/null
	base=http://$(docker port "$name" 8080/tcp | head -n 1)
	for _ in $(seq 60); do
		[ "$(docker inspect -f '{{.State.Health.Status}}' "$name")" = healthy ] && return 0
		sleep 1
	done
	fail "the container did not become healthy"
}

start
code=$(docker logs "$name" 2>&1 | sed -n 's/.*setup_code=\([A-Z0-9-]*\).*/\1/p' | head -n 1)
[ -n "$code" ] || fail "no setup code in the log"

jar=$work/jar
H='X-Owncms-Request: 1'
api() { # method path [curl args...]
	local method=$1 path=$2
	shift 2
	curl -fsS -b "$jar" -c "$jar" -H "$H" -X "$method" "$base$path" "$@"
}

echo "--- setup"
api POST /api/setup -H 'Content-Type: application/json' \
	-d "{\"code\":\"$code\",\"email\":\"admin@example.com\",\"password\":\"a long test password 1\"}" >/dev/null ||
	fail "setup with the code failed"
api POST /api/sites -H 'Content-Type: application/json' -d '{"key":"blog","name":"Blog","public":true}' >/dev/null ||
	fail "creating a site failed"

echo "--- upload an image"
# An 800x400 PNG with a gradient, written without any image tool.
python3 - "$work/photo.png" <<'EOF'
import struct, sys, zlib
w, h = 800, 400
rows = b"".join(b"\x00" + bytes(v for x in range(w) for v in (x * 255 // w, y * 255 // h, 128)) for y in range(h))
def chunk(t, d):
    return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xffffffff)
png = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b"")
open(sys.argv[1], "wb").write(png)
EOF
medium=$(api POST /api/sites/blog/media -F "file=@$work/photo.png;type=image/png") || fail "the upload failed"
id=$(python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])' <<<"$medium")

for format in webp avif; do
	out=$work/variant.$format
	type=$(curl -fsS -o "$out" -w '%{content_type}' "$base/content/blog/media/$id/photo.png?w=320&format=$format") ||
		fail "the $format variant could not be read"
	[ "$type" = "image/$format" ] || fail "the $format variant came as $type"
	[ -s "$out" ] || fail "the $format variant is empty"
	echo "ok    $format variant, $(wc -c <"$out" | tr -d ' ') bytes"
done

echo "--- restart on the same volume"
docker stop -t 30 "$name" >/dev/null
docker rm "$name" >/dev/null
start
api POST /api/session -H 'Content-Type: application/json' \
	-d '{"email":"admin@example.com","password":"a long test password 1"}' >/dev/null || fail "sign-in after the restart failed"
api GET /api/sites/blog/media/"$id" >/dev/null || fail "the image is gone after the restart"
docker exec "$name" sh -c 'test -f /data/owncms.db && test -f /data/secret.key && test -d /data/media && test -d /data/tmp' ||
	fail "the data directory lacks owncms.db, secret.key, media/ or tmp/"
[ "$(docker exec "$name" id -u)" = 10001 ] || fail "the container does not run as user 10001"

echo "image test passed: $image"
