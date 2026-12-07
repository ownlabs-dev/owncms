# Backups

OwnCMS backs up the whole instance, encrypted and incremental, to places
away from the server: a bucket in S3-compatible object storage, a server
you reach over SFTP (such as a storage box), or a folder on another disk of
the server. Backups run inside `owncms serve` on a schedule or when you ask,
and the command line can make them too. A whole instance comes back with
`owncms restore`.

## What a backup holds

| Part | What |
|------|------|
| `owncms.db` | the SQLite database, a consistent copy made while OwnCMS runs: sites, content types, entries with their history, people with their password hashes, access tokens (as hashes), the activity log, the settings of storages and places for backups (their keys sealed) |
| `owncms-db.jsonl` | instead of `owncms.db` when the data is in Postgres (`-database`): every table from one consistent snapshot, see [With Postgres](#with-postgres) |
| `secret.key` | the key that opens what is sealed in the database (the keys of storages and places for backups, two-factor secrets) |
| `media/` | the images and files kept in the data directory |

Not in a backup:

- **Variants of images** (the sizes and formats made for websites): they are
  made again the first time they are asked for.
- **Images and files kept on another storage** (S3 or SFTP, see
  [[Images and files|Media]]). They stay where they are, and a restored OwnCMS reaches
  them again with the keys in the database (the secret key is in the
  backup). Back them up at their provider (versioning of the bucket,
  snapshots of the storage box). The Backups page says how many there are.
- `tmp/`, `backup-cache/`, `owncms.lock`, and `backup-target.json` /
  `backup-target.key` of the command line.

Because `secret.key` is in it, a backup is as sensitive as the server. At
the place everything is encrypted with a key of its own (the recovery key),
so the provider sees only scrambled data.

## Backups in the administration

**Backups** in the sidebar, for administrators of all sites signed in with a
password (not with an access token: a place receives every site's data and
the secret key).

1. **Add a place for backups**: a name, the kind (object storage, a server
   over SFTP, or a folder on this server that exists and lies outside the
   data directory), its connection, and when backups run and which are kept.
   **Test connection** writes, reads back and deletes a small file there.
   A place for backups should not be the bucket or folder that keeps images
   and files; use a folder of its own.
2. After the first place, OwnCMS shows the **recovery key** once. Keep it
   somewhere other than this server (a password manager): without it nobody
   can read the backups, also not you. Until someone confirms **I've kept it
   safe**, the Backups page offers to show it again (each time is in the
   activity log); after that it is never shown again. Every place uses the
   same key; OwnCMS keeps it sealed with `secret.key`.
3. Each place has its own page: **Back up now**, the **schedule** (daily times
   on the server's clock, `03:00` unless you change it; none means only when
   you start one), **which backups are kept** (by default the newest of each
   of the last 7 days, 4 weeks and 6 months, plus the newest *n*), the
   **recent runs** with their result and size, and **the backups kept
   there** with the name to restore one by. **Change connection** changes
   the address or the keys; a saved password or key is kept only while the
   settings lead to the same place, and the new settings must still lead to
   its backups.

A backup starts within a minute of its time; one backup runs at a time,
others wait. A scheduled backup cut off by a stop of OwnCMS runs again right
after the next start. After each backup, old ones are removed by the
keeping rule. Removing a place keeps the backups there; adding the same
place again takes them as they are. A place that holds backups made with
another recovery key is refused.

Every change is in the activity log (`backup.target_add`, `backup.run`, …).
A problem is described in plain words; the technical detail is only in the
server log, never with passwords or keys.

## The command line

The same backups can be made without the administration, for scripts and
servers without a browser. In Docker run them in the container.

```sh
owncms backup init  -data /data   # once: set up the place, prints the recovery key
owncms backup run   -data /data   # back up now (safe while OwnCMS runs)
owncms backup list  -data /data   # the backups there
owncms backup prune -data /data   # remove old ones (7 daily, 4 weekly, 6 monthly)
owncms backup check -data /data [-read-data]   # is every backup complete?
owncms backup forget -data /data <id>          # remove one that cannot be read any more
```

- The place is described in `backup-target.json` (`-target`, default in the
  data directory). With the data in Postgres give `-database` (or
  `OWNCMS_DATABASE`) as for `serve`.
- `init` writes the recovery key to `backup-target.key` (`-key-file`), sealed
  with `secret.key`; `OWNCMS_BACKUP_RECOVERY_KEY` gives it instead.
- `-cache` (default `<data>/backup-cache`, `""` for none) keeps which files
  were unchanged, so they are not read again.
- `prune` takes `-keep-last`, `-keep-daily`, `-keep-weekly`, `-keep-monthly`
  and `-dry-run`.
- Progress goes to standard error, the id of a new backup to standard output.
- These places are separate from those in the administration; use another
  folder or prefix for each.

### Settings

`backup-target.json` holds credentials: it must belong to the user running
OwnCMS (or root) and have mode 0600. Unknown fields are refused. Every field
except `host_keys` and `private_key_file` can be overridden as
`OWNCMS_BACKUP_<FIELD>` (for example `OWNCMS_BACKUP_SECRET_ACCESS_KEY`). The
fields are the same as OwnMail's.

| Field | Kind | |
|-------|------|-|
| `type` | all | `s3`, `sftp` or `local` |
| `endpoint` | s3 | base address, empty for Amazon S3; `https://` (`http://` only on 127.0.0.1/localhost) |
| `region`, `bucket` | s3 | required; `prefix` optional (a folder in the bucket) |
| `path_style` | s3 | `true` for MinIO and bucket names with dots |
| `access_key_id`, `secret_access_key` | s3 | the access key |
| `addr`, `user` | sftp | `host:port` (22 if left out) and the user |
| `password` or `private_key_file` (+ `private_key_passphrase`) | sftp | how to sign in |
| `host_keys` | sftp | **required**: the server's public keys (`ssh-keyscan -p 23 host`) |
| `root` | sftp | optional folder (must exist) |
| `dir` | local | absolute path of an existing folder |

```json
{"type": "sftp", "addr": "u12345.your-storagebox.de:23", "user": "u12345",
 "password": "…", "host_keys": ["[u12345.your-storagebox.de]:23 ssh-ed25519 AAAA…"], "root": "owncms"}
```

For a place set up in the administration, write its settings into such a
file to restore from it.

## Restoring a whole instance

Needs only the place's settings and the recovery key: the old server and
its `secret.key` may be gone.

1. Stop OwnCMS. The restore refuses to run while `owncms serve` holds the
   data directory, and holds it itself while it writes.
2. Restore into an **empty** data directory (it is created if missing; an
   empty `media/` folder is fine), and with Postgres into an **empty**
   database:

   ```sh
   owncms restore -data /data -target /root/backup-target.json -list
   owncms restore -data /data -target /root/backup-target.json -snapshot latest
   owncms restore -data /data -database "$OWNCMS_DATABASE" -target /root/backup-target.json -snapshot latest
   ```

3. Start OwnCMS on it (with the same `-database`) and sign in as before.

What it does:

- The recovery key comes from `-recovery-key-file`, else
  `OWNCMS_BACKUP_RECOVERY_KEY`, else it is asked for (not shown while
  typing), or read from the first line of standard input. Never from a flag.
- **Never overwrites.** If `secret.key`, `owncms.db` (and its journals) or a
  `media/` folder with files exist, it stops and names them; a database
  with rows stops it too.
- A backup of SQLite restores the file; with `-database` it is copied into
  Postgres instead. A backup of Postgres is loaded into the database given
  with `-database`, or into a new SQLite database in the data directory. So
  a restore can also move an instance between the two.
- Sessions, access tokens, places for backups and storages come back as
  they were; the places keep running on their schedule after the start.
  Images and files on other storages are read from there again.
- Everything from the place is treated as untrusted: files are written only
  below the data directory, never over anything, and links are refused.

## With Docker

With the compose file of [[Docker|Docker]], OwnCMS runs as user 10001 in
its container. Object storage and SFTP need nothing more; a folder on the
server (another disk, a mounted NAS) has to be mounted into the container.

### A folder for backups

The folder must exist and belong to user 10001, so OwnCMS can write to it:

```sh
sudo mkdir -p /srv/owncms-backups
sudo chown 10001:10001 /srv/owncms-backups
sudo chmod 700 /srv/owncms-backups
```

Mount it in a `docker-compose.override.yml` next to `docker-compose.yml`
(Compose reads it by itself; if `.env` sets `COMPOSE_FILE`, add
`:docker-compose.override.yml` there):

```yaml
services:
  owncms:
    volumes:
      - /srv/owncms-backups:/backups
```

Run `docker compose up -d`, then add a place of the kind **Folder on this
server** with the folder `/backups`.

### Restoring with Docker

A restore needs an empty data volume, the place's settings and the
recovery key. On a new server, set up the compose file, `.env` (and the
override with the folder, if the backups are in one) as before, but don't
start OwnCMS yet. On the same server, stop OwnCMS and remove the old
volume first (`docker compose down`, then
`docker volume rm owncms_owncms-data`; only when you are sure the backups
are there).

1. Write the place's settings to `backup-target.json` (see
   [Settings](#settings)), for the folder above:
   `{"type": "local", "dir": "/backups"}`. The file must belong to the user
   running OwnCMS and be readable only by it, so copy it into the data
   volume as user 10001, where `restore` looks for it by default:

   ```sh
   docker compose run --rm -T --entrypoint sh owncms \
     -c 'umask 077 && cat > /data/backup-target.json' < backup-target.json
   ```

2. See which backups are there. Listing needs the recovery key too; it is
   asked for (not shown while typing):

   ```sh
   docker compose run --rm owncms restore -list
   ```

   Without a terminal, give it on standard input with `-T`
   (`printf '%s\n' "$KEY" | docker compose run --rm -T owncms restore -list`)
   or from the environment:
   `docker compose run --rm -e OWNCMS_BACKUP_RECOVERY_KEY owncms restore -list`
   with `OWNCMS_BACKUP_RECOVERY_KEY` exported in your shell.

3. Restore, remove the settings file again, and start:

   ```sh
   docker compose run --rm owncms restore -snapshot latest
   docker compose run --rm --entrypoint rm owncms /data/backup-target.json
   docker compose up -d
   ```

With `docker-compose.postgres.yml`, `docker compose run` starts Postgres
first, and the restore loads the data into it (`OWNCMS_DATABASE` is set in
the container); its volume must be new or the database empty.

## With Postgres

OwnCMS does not need `pg_dump`. When the data is in Postgres, a backup
holds a dump OwnCMS makes itself: every table in one transaction that sees
the database as it was when it began (repeatable read, read only), on a
connection of its own while OwnCMS keeps running. The database user needs
only the rights OwnCMS has anyway. A restore loads it in one transaction,
so a restore that fails leaves the database empty.

## The format

The format at a place is fixed (format version 1, the same as OwnMail's):

| Name | What |
|------|------|
| `config` | format version, a random id and the data key, encrypted with the recovery key |
| `objects/<2>/<64 hex>` | file contents in pieces of at most 8 MiB, and the pages of the file lists; each encrypted on its own |
| `snapshots/<UTC time>-<id>` | one per backup: the parts and the pages that list their files |
| `locks/<id>` | present while a backup or clean-up writes |

- The recovery key is 32 random bytes shown as 11 groups of 5 letters and
  digits with a check sum. A random data key encrypts everything with
  AES-256-GCM, each piece bound to its name; names of pieces are keyed
  hashes of their content.
- Incremental: a piece already at the place is not uploaded again. The
  cache in `<data>/backup-cache` (names, sizes, times, no content) saves
  reading unchanged files; deleting it only makes the next backup slower.
- Safe to interrupt: the snapshot is written last; a backup that stops
  leaves only unused pieces, which the next clean-up removes. A lock left by
  a crashed run is taken over after 30 minutes.
- Files that cannot be read or change while read are left out and listed
  with the run; everything else is saved.
