# OwnCMS as a systemd service

OwnCMS is one binary. On a server without containers it runs as a systemd
service with
[`deploy/owncms.service`](https://github.com/ownlabs-dev/owncms/blob/main/deploy/owncms.service),
behind a reverse proxy that serves it over HTTPS. With Docker, see
[[Docker|Docker]].

## Install

As root, with the `owncms` binary for the server's architecture (built
with `make build`, or copied out of the image with
`docker create --name x ghcr.io/ownlabs-dev/owncms:latest && docker cp x:/usr/local/bin/owncms . && docker rm x`):

```sh
useradd --system --home-dir /var/lib/owncms --shell /usr/sbin/nologin owncms
install -m 0755 owncms /usr/local/bin/owncms
install -m 0644 deploy/owncms.service /etc/systemd/system/owncms.service
install -d -m 0750 /etc/owncms
printf 'OWNCMS_URL=https://cms.example.com\n' > /etc/owncms/owncms.env
systemctl daemon-reload && systemctl enable --now owncms
journalctl -u owncms | grep setup_code
```

Open `https://cms.example.com/admin/` (through the reverse proxy, below)
and create the first admin with the setup code.

## What the unit sets

- Data in `/var/lib/owncms` (`StateDirectory`, mode 0700): the database,
  `secret.key`, `media/` and `tmp/` (see [[Reference|Reference]]). Back it
  up as a whole; without `secret.key` the keys of storages kept in the
  database cannot be read.
- Settings in `/etc/owncms/owncms.env` as `OWNCMS_<FLAG>` (see
  [[Reference|Reference]]); restart the service after changing it. For
  Postgres, set `OWNCMS_DATABASE=postgres://…` there (the file is readable
  only by root, so the password does not show in the list of processes).
- The web interface on `127.0.0.1:8080`, plain HTTP, for the reverse proxy;
  `OWNCMS_TRUSTED_PROXIES=127.0.0.1/32,::1/128`, so a proxy on the same
  server is believed for the visitor's address and HTTPS.
- No capability, and the usual hardening (`ProtectSystem=strict`,
  `NoNewPrivileges`, a system call filter, …). Writing executable memory
  stays allowed: the encoder for AVIF images needs it.
- `TimeoutStopSec=40s`: OwnCMS finishes running requests on `SIGTERM`.

## The reverse proxy

The proxy serves HTTPS for the name and forwards everything to
`127.0.0.1:8080`, with `X-Forwarded-For` and `X-Forwarded-Proto`. With
Caddy:

```
cms.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

## Updates and the admin password

- Update: replace `/usr/local/bin/owncms` and `systemctl restart owncms`.
  OwnCMS shows on its Updates page when a new version is out; it cannot
  replace itself here (see [[Updates|Updates]]).
- Lost the admin password:

  ```sh
  sudo -u owncms /usr/local/bin/owncms admin reset-password -data /var/lib/owncms you@example.com
  ```

  prints a new password, ends every session of that person and turns their
  two-factor sign-in off. With Postgres, add
  `-database "$OWNCMS_DATABASE"` (or set it in the environment).
