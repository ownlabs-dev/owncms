# Updates

OwnCMS tells you when a new version is out, and depending on how it runs it
can update itself after one click. Versions and image tags are explained in
[[Releases|Releases]].

Only administrators of all sites who signed in with a password see the
**Updates** page, start an update or change how it is done. Access tokens
(and with them AI programs) never do.

## Noticing a new version

Every 6 hours `owncms serve` asks GitHub's list of OwnCMS releases for the
newest one (`GET https://api.github.com/repos/ownlabs-dev/owncms/releases/latest`).
Nothing about the server goes with the request: no version, no name, no
address beyond the connection itself, no cookies; the User-Agent is a fixed
string. The first question comes a minute after the start; the answer is
kept across restarts.

When a newer release is out, administrators of all sites see a quiet line
on every page, "Version X is available", and the **Updates** page shows the
running and the newest version, what changed, how this server updates, an
**Update now** button and how the last update went.

- **Turn it off** on the Updates page, or for good with
  `-update-check=false` (`OWNCMS_UPDATE_CHECK=false`); then OwnCMS never
  asks.
- A **development build** (`edge`, a pre-release, or a binary built from
  source) is never offered updates and does not ask. Run a release to get
  them.

## How the click updates

The Updates page, *How this server updates*, has three choices.

### On this server, by itself (the update container)

The default with the
[`docker-compose.yml`](https://github.com/ownlabs-dev/owncms/blob/main/docker-compose.yml)
at the root of the repository (see [[Docker|Docker]]). A second service,
`updater`, runs the same image with `owncms updater`.

**It has the Docker socket, so it can control Docker on this server.**
Whoever takes over that container can take over the server. It is set up to
keep that small, but if you do not want it, remove the `updater` service
and the `OWNCMS_UPDATES_DIR` line from the compose file and update by hand.

What happens after "Update now":

1. OwnCMS writes `{"version":"X.Y.Z"}` into a volume (`owncms-updates`)
   that only OwnCMS and the update container share.
2. The update container takes the request and checks it:
   - the version must be a published release of `ownlabs-dev/owncms` (it
     asks GitHub itself, not OwnCMS);
   - the image is the one the release names, `ghcr.io/ownlabs-dev/owncms`,
     pinned by its digest (the release notes end with
     `Image: ghcr.io/ownlabs-dev/owncms@sha256:…`); the downloaded image must
     carry that digest and say it is that version;
   - it only touches the one container labelled
     `dev.owncms.updatable=<id>`, where `<id>` is its own
     `OWNCMS_UPDATER_ID` (the compose file sets both to the project name),
     and only if that container runs an OwnCMS release older than the
     requested one.
3. It downloads the image, stops the old container, creates a new one with
   the same settings (environment, ports, volumes, networks, labels, restart
   policy), starts it and waits up to 3 minutes for its health check.
4. If the new version is not healthy, it removes it and starts the old
   container again ("Went back"). Otherwise it removes the old container.
5. It writes how it went into the shared volume; the page shows it.

The moving tag in the compose file (`latest`, or `X` / `X.Y` when the new
version belongs to it) is pointed at the new image, so a later
`docker compose up -d` keeps the new version. With an exact version
(`OWNCMS_IMAGE=…:0.2.0`) the new container names the image by digest;
change `OWNCMS_IMAGE` in `.env` afterwards, or `docker compose up -d` goes
back to the version it names.

How the container is restricted (see the compose file): no published ports,
its own network (it only reaches out to ask for releases, and Docker pulls
the image), read-only file system, no capabilities, `no-new-privileges`. It
runs as root because the Docker socket belongs to root. Its health check is
`owncms updater -alive` (it writes a sign of life every 20 seconds); the
Updates page shows whether it runs.

The update container itself is not replaced by a click; it gets the new
image with the next `docker compose pull && docker compose up -d`.

Flags of `owncms updater` (also as `OWNCMS_<NAME>`):

| Flag | Default | |
|------|---------|---|
| `-updater-id` | | the value of `dev.owncms.updatable` on the container to update (required) |
| `-updates-dir` | `/updates` | the shared volume |
| `-docker-socket` | `/var/run/docker.sock` | the Docker socket |
| `-health-timeout` | `3m` | how long the new version has to pass its health check |
| `-alive` | | only check that the update container runs, and exit (its health check) |

`owncms serve -updates-dir /updates` (`OWNCMS_UPDATES_DIR`) is the other
end; without it this choice is not offered.

### Through your hosting platform (a deploy hook)

For platforms that deploy from a compose file and can redeploy on a call,
like Coolify. OwnCMS sends `POST` to the address you enter, with
`Authorization: Bearer <token>` if you enter a token. The platform then
pulls the image again, so the compose file must name a moving tag
(`latest`, the default, or `0`).

On Coolify:

1. Keys & Tokens → API tokens: create a token with the permission
   **deploy**.
2. Open the OwnCMS resource → Webhooks: copy the **Deploy Webhook** address
   (`https://<coolify>/api/v1/deploy?uuid=…&force=false`).
3. In OwnCMS, Updates → How this server updates: choose **Through your
   hosting platform**, paste the address and the token, save.

The page never shows the saved address again, only where it goes (for
example `https://coolify.example.com`), since some platforms put a secret
into it; leave the field empty to keep it, or enter a new one. The token is
stored sealed with the secret key (`secret.key` in the data directory) and
never shown again; it does not appear in logs or the activity log. A saved
token goes only to the site it was saved for (scheme, host and port): a new
address on another site is refused until the token is entered again or
removed, and removing the address removes the token with it. The page says
"Waiting" until the new version runs, then "Updated". The platform does not
check releases itself: it redeploys whatever the moving tag names, which is
the newest release.

### By hand

Notice and instructions only:

- Docker Compose: `docker compose pull && docker compose up -d` in the folder
  with the compose file.
- Coolify: Redeploy the resource.
- systemd: replace `/usr/local/bin/owncms` with the new release's binary
  and `systemctl restart owncms` ([[systemd|systemd]]).

## API

For administrators of all sites signed in with a password (changing
requests need the header `X-Owncms-Request: 1`); access tokens are refused:

| | |
|---|---|
| `GET /api/updates` | the version, the newest release (`latest` with `notes`), `available`, `method`, the update container's state, the platform's address (never the token), `last` (how the last update went), `in_progress` |
| `POST /api/updates/check` | ask now (at most every 30 seconds) |
| `PUT /api/updates/settings` | `{"check", "method", "hook_url", "hook_token"}`; `method` is `container`, `hook` or `manual`; missing fields stay, `""` removes the address or token |
| `POST /api/updates` | `{"version": "X.Y.Z"}` starts the update (`202`); `GET /api/updates` tells how it goes |

The version that runs is also in `GET /api/session` (`"version"`).
