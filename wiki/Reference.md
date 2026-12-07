# Reference

## Commands

| Command | Does |
|---------|------|
| `owncms serve [flags]` | runs OwnCMS |
| `owncms version` | prints the version |
| `owncms updater [flags]` | the update container: replaces OwnCMS's container with a new release when an administrator asks, and goes back if it does not start (see [[Updates|Updates]]) |
| `owncms admin reset-password [-data DIR] [-database URL] <email>` | sets a new password for a person, prints it once, turns their two-factor sign-in off and ends all their sessions |
| `owncms backup init\|run\|list\|prune\|check\|forget [flags]` | backs up to a place described in a file; see [[Backups|Backups]] |
| `owncms restore -list\|-snapshot <id\|latest> [flags]` | restores a whole instance into an empty data directory (and database); see [[Backups|Backups]] |

Every flag can also be set in the environment as `OWNCMS_<NAME>`, with `-`
as `_` (`-trusted-proxies` is `OWNCMS_TRUSTED_PROXIES`). A flag on the
command line wins. `backup` and `restore` take only `OWNCMS_DATA` and
`OWNCMS_DATABASE` from the environment.

## Flags of `backup` and `restore`

| Flag | Of | Meaning |
|------|----|---------|
| `-data` | both | the data directory (`/data`); `restore` creates it if missing |
| `-database` | both | Postgres, as for `serve`; for `restore` an empty database to restore into |
| `-target` | both | the settings of the place (default `<data>/backup-target.json`, mode 0600); `OWNCMS_BACKUP_<FIELD>` overrides fields |
| `-key-file` | backup | the recovery key sealed with `secret.key` (default `<data>/backup-target.key`) |
| `-cache` | backup | the cache of unchanged files (default `<data>/backup-cache`; `""` for none) |
| `-keep-last`, `-keep-daily`, `-keep-weekly`, `-keep-monthly`, `-dry-run` | backup prune | which backups are kept (0, 7, 4, 6) |
| `-read-data` | backup check | also download and verify every piece |
| `-list`, `-snapshot` | restore | list the backups, or restore one (`latest` for the newest) |
| `-recovery-key-file` | restore | read the recovery key from a file instead of asking |

`OWNCMS_BACKUP_RECOVERY_KEY` gives the recovery key to both.

## Flags of `serve`

| Flag | Default | Meaning |
|------|---------|---------|
| `-data` | `/data` | data directory: the secret key, the SQLite database, uploaded images and files (unless they are kept elsewhere, see [[Images and files|Media]]) |
| `-database` | empty | Postgres to keep the data in, as `postgres://user:password@host:5432/name?sslmode=require`; empty keeps it in SQLite in the data directory. Prefer `OWNCMS_DATABASE`: a flag with a password shows in the list of processes |
| `-listen` | `:8080` | address of the web interface and the API, plain HTTP behind a reverse proxy |
| `-trusted-proxies` | empty | addresses or CIDRs of reverse proxies whose `X-Forwarded-For` and `X-Forwarded-Proto` are believed, separated by commas |
| `-url` | empty | the address OwnCMS is reached at, such as `https://cms.example.com`, for the links in `llms.txt` and Markdown; empty takes it from each request |
| `-max-upload` | `50` | the largest image or file that can be uploaded, in MB (1 to 10240) |
| `-updates-dir` | empty | the volume shared with the update container, which then updates OwnCMS when an administrator asks; empty for none ([[Updates|Updates]]) |
| `-update-check` | `true` | look for new versions every 6 hours (nothing about the server is sent); `false` turns it off for good |
| `-insecure-http` | `false` | lets the session cookie work over plain HTTP on any host name (only for test setups; localhost always works) |
| `-webhooks-allow-private` | `false` | lets [[webhooks|Webhooks]] call addresses on the server itself and in the local network, also over plain `http://`; only for trying webhooks out locally, never in production |

## The data directory

| Path | What |
|------|------|
| `owncms.db` (with `-wal`, `-shm`) | the database, unless `-database` names Postgres |
| `media/` | the content of uploaded images and files, with the variants of images |
| `tmp/` | uploads while they are checked; emptied at every start |
| `secret.key` | the key that seals secrets kept in the database (the keys of storages for media, the secrets of webhooks); back it up with the database, it cannot be made again |
| `backup-cache/` | what backups found unchanged, so they read less; may be deleted |
| `backup-target.json`, `backup-target.key` | the place and the sealed recovery key of `owncms backup` (only if you use it) |
| `owncms.lock` | held while `owncms serve` runs, so two never use one directory |

The directory is made accessible only to the user OwnCMS runs as. Back it
up (and the Postgres database) with [[Backups|Backups]].

## The first administrator

At the first start OwnCMS prints a one-time setup code to its log
(`setup_code=…`). Open `/admin/` and enter it with your address and a
password of 10 to 200 characters. The code is useless once the first
administrator exists.

## Addresses

| Path | What |
|------|------|
| `/admin/` | the administration; `/` leads there |
| `/api/` | the administration API (session cookie with the header `X-Owncms-Request: 1`, or an access token) |
| `/api/mcp` | the endpoint for AI programs, access tokens only |
| `/content/<site>/` | the read API for websites: published content as JSON and Markdown, `llms.txt`; see [[Reading content|Reading-Content]] |
