# OwnCMS with Docker

OwnCMS runs on any server with Docker and the Compose plugin. The
[`docker-compose.yml`](https://github.com/ownlabs-dev/owncms/blob/main/docker-compose.yml)
at the root of the repository starts three containers:

- **`owncms`**: OwnCMS itself. Its web interface, the APIs and the endpoint
  for AI programs (port 8080, plain HTTP) are reachable only from Caddy.
- **`caddy`**: serves OwnCMS over HTTPS on port 443 under your name, with a
  certificate from Let's Encrypt, and redirects port 80 to it.
- **`updater`**: updates OwnCMS when an administrator clicks "Update now"
  (see [[Updates|Updates]]). It has the Docker socket and can control
  Docker on the server; remove it (and `OWNCMS_UPDATES_DIR`) to update by
  hand.

The image is `ghcr.io/ownlabs-dev/owncms` for `linux/amd64` and
`linux/arm64`: `X.Y.Z`, `X.Y`, `X` and `latest` are releases, `edge`
follows `main` (see [[Releases|Releases]]).

Already running a reverse proxy? See [Behind your own reverse
proxy](#behind-your-own-reverse-proxy). Without Docker, see
[[systemd|systemd]].

## Start

Point the name (an `A` and, if the server has IPv6, an `AAAA` record) at
the server and open ports 80 and 443. Then:

```sh
mkdir owncms && cd owncms
curl -fsSLO https://raw.githubusercontent.com/ownlabs-dev/owncms/main/docker-compose.yml
cat > .env <<'EOF'
OWNCMS_DOMAIN=cms.example.com
OWNCMS_ACME_EMAIL=you@example.com
EOF
docker compose up -d
docker compose logs owncms | grep setup_code
```

Open `https://cms.example.com/admin/` and create the first admin with the
setup code, your e-mail address and a password. The code is useless once
the first admin exists; until then a new one is printed on every start.

Keep the settings in `.env` next to the compose file: every later
`docker compose` command (`logs`, `pull`, `down`) reads them from there.

| Variable | |
|----------|---|
| `OWNCMS_DOMAIN` | required: the name OwnCMS is reached at, without `https://` |
| `OWNCMS_ACME_EMAIL` | optional but recommended: the certificate authority's contact; with it Caddy falls back to ZeroSSL when Let's Encrypt cannot issue |
| `OWNCMS_IMAGE` | image to run, default `ghcr.io/ownlabs-dev/owncms:latest`; `…:X.Y.Z` stays on one version, `…:edge` follows development |
| `OWNCMS_MAX_UPLOAD` | the largest upload in MB, default `32` |
| `TZ` | time zone, default `UTC`; the times of scheduled backups are on this clock |
| `CADDY_TLS` | `acme` (default) or `internal` (a certificate from Caddy's own authority, for tests); nothing else |
| `HTTP_PORT`, `HTTPS_PORT` | the server's ports Caddy listens on, default `80` and `443` |
| `OWNCMS_URL` | the address OwnCMS is reached at, default `https://<OWNCMS_DOMAIN>`; with `HTTPS_PORT` other than 443 set it to `https://<OWNCMS_DOMAIN>:<HTTPS_PORT>` |

Every flag of `owncms serve` can also be set as `OWNCMS_<FLAG>` in the
`environment` of the `owncms` service (see [[Reference|Reference]]). The
file sets `OWNCMS_URL` (unless `.env` does; it makes the addresses of
images and files in entries, their `srcset`, and the links in `llms.txt`
and Markdown) and `OWNCMS_TRUSTED_PROXIES` to Caddy's address.

## With Postgres

OwnCMS keeps its data in SQLite in its volume by default. To keep it in
Postgres instead, add
[`docker-compose.postgres.yml`](https://github.com/ownlabs-dev/owncms/blob/main/docker-compose.postgres.yml),
which starts a Postgres container and sets `OWNCMS_DATABASE`:

```sh
curl -fsSLO https://raw.githubusercontent.com/ownlabs-dev/owncms/main/docker-compose.postgres.yml
printf 'POSTGRES_PASSWORD=%s\nCOMPOSE_FILE=docker-compose.yml:docker-compose.postgres.yml\n' "$(openssl rand -hex 24)" >> .env
docker compose up -d
```

`COMPOSE_FILE` in `.env` makes every later `docker compose` command use
both files. Images and files and the secret key stay in the `owncms-data`
volume; back up both volumes. A Postgres of your own works too: leave out
the second file and set `OWNCMS_DATABASE` in the `owncms` service (see
[[Reference|Reference]]).

## How the containers are set up

- **Network.** OwnCMS and Caddy share the network `owncms`
  (`10.255.26.0/28`). Caddy has the fixed address `10.255.26.2`, and
  `OWNCMS_TRUSTED_PROXIES` names only it: OwnCMS believes the visitor's
  address (for the sign-in limits) and `https` (for the secure session
  cookie) from Caddy and from nothing else. Port 8080 is not published. If
  the range clashes with a network or route on your server, change it in
  the file at all places (the subnet with its `ip_range`, Caddy's address,
  `OWNCMS_TRUSTED_PROXIES`).
- **Users.** OwnCMS runs as user 10001 without any capability. Caddy's
  image runs as root (its volumes belong to root); the file drops every
  capability except binding ports 80 and 443 and sets `no-new-privileges`.
- **Caddy's configuration** is part of the compose file (`configs`), so
  there is only one file to keep. Run
  `docker compose up -d --force-recreate caddy` after editing it.
- **Health check.** The image checks `http://127.0.0.1:8080/api/setup`.

## Testing on your own computer

Without a public name, use a name below `.localhost` and Caddy's own
certificate authority:

```sh
printf 'OWNCMS_DOMAIN=cms.localhost\nCADDY_TLS=internal\n' > .env
docker compose up -d
```

`cms.localhost` resolves to your own computer in browsers and `curl`. The
browser warns about the certificate unless you trust Caddy's root
certificate:
`docker compose cp caddy:/data/caddy/pki/authorities/local/root.crt .`.

With ports 80 and 443 taken, set `HTTP_PORT` and `HTTPS_PORT`, and
`OWNCMS_URL` with the port, so that the addresses OwnCMS gives out (images
and files, `llms.txt`, Markdown) work:

```sh
printf '%s\n' OWNCMS_DOMAIN=cms.localhost CADDY_TLS=internal \
  HTTP_PORT=8080 HTTPS_PORT=8443 OWNCMS_URL=https://cms.localhost:8443 > .env
docker compose up -d
```

Then open `https://cms.localhost:8443/admin/`. Caddy's redirect from
`http://` always leads to port 443, so with another `HTTPS_PORT` open the
`https://` address with its port directly.

## Data, updates, backups

- Everything lives in the `owncms-data` volume (`/data`): the database
  (`owncms.db`, unless Postgres is used), `secret.key`, `media/` with the
  uploaded images and files, and `tmp/`. Without `secret.key` the keys of
  storages kept in the database cannot be read. Stop the container for a
  consistent copy:

  ```sh
  docker compose stop owncms
  docker run --rm -v owncms_owncms-data:/data -v "$PWD":/backup alpine \
    tar czf /backup/owncms-data.tar.gz -C /data .
  docker compose start owncms
  ```

  (Compose puts the project name in front of volume names; the file sets
  the project name `owncms`, so the volume is `owncms_owncms-data`.)
- Backups while OwnCMS runs, encrypted, to object storage, a server over
  SFTP or a folder mounted into the container, and restoring them: see
  [[Backups|Backups]] (section "With Docker").
- Updating: Updates → **Update now** (the update container replaces
  OwnCMS and goes back if the new version does not start), or by hand
  `docker compose pull && docker compose up -d`. See [[Updates|Updates]].
  OwnCMS stops cleanly within the 40 s the file allows.
- Lost the admin password:
  `docker compose exec owncms owncms admin reset-password you@example.com`.

## Behind your own reverse proxy

When the server already has a reverse proxy for ports 80 and 443, run only
the OwnCMS container:

```sh
docker run -d --name owncms --restart unless-stopped -v owncms-data:/data \
  -e OWNCMS_URL=https://cms.example.com -e OWNCMS_TRUSTED_PROXIES=172.17.0.1 \
  -p 127.0.0.1:8080:8080 ghcr.io/ownlabs-dev/owncms:latest
docker logs owncms 2>&1 | grep setup_code
```

The proxy serves HTTPS for the name and forwards everything to port 8080,
setting `X-Forwarded-For` and `X-Forwarded-Proto`. With Caddy on the host:

```
cms.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

`OWNCMS_TRUSTED_PROXIES` is the address the proxy's requests come from as
OwnCMS sees them: with port 8080 published on `127.0.0.1` and a proxy on
the host, that is the Docker bridge's gateway (`172.17.0.1` on the default
bridge, see `docker network inspect bridge`). For a proxy in a container,
put both on one network instead of publishing 8080 and name the proxy's
address. Without it every visitor looks like the proxy and shares its
sign-in limits.

The image runs as user 10001 with its data in `/data`, and is built with
`docker build -t owncms .` from the repository.
