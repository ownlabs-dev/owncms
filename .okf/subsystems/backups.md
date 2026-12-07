---
type: Subsystem
title: Backups
description: Encrypted, incremental backups of a whole instance to S3, SFTP or a folder, on a schedule or on demand, and restoring an instance on the command line; adapted from OwnMail.
tags: [backups, restore, depot, panzerschrank]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T18:00:00Z }
sources:
  - id: backup-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/backup/backup.go
    title: internal/backup/backup.go
  - id: restore-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/backup/restore.go
    title: internal/backup/restore.go
  - id: repo-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/backup/repo/repo.go
    title: internal/backup/repo/repo.go
  - id: target-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/target/target.go
    title: internal/target/target.go
  - id: control-backups
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/backups.go
    title: internal/control/backups.go
  - id: control-backuprun
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/control/backuprun.go
    title: internal/control/backuprun.go
  - id: dump-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/store/dump.go
    title: internal/store/dump.go
  - id: cmd-backup
    resource: https://github.com/ownlabs-dev/owncms/blob/main/cmd/owncms/backup.go
    title: cmd/owncms/backup.go and restore.go
  - id: wiki
    resource: https://github.com/ownlabs-dev/owncms/wiki/Backups
    title: wiki Backups
---

# Pieces

| Package | What |
|---------|------|
| `internal/backup/repo` | the backup format: encrypted, deduplicating, with locks, prune and check; copied unchanged from OwnMail[^repo-go] |
| `internal/target` | the settings of a place (S3, SFTP, a folder), checking and opening them; shared by storages for media and places for backups, plus the settings file of the command line[^target-go] |
| `internal/backup` | the parts of a snapshot of a data directory and the restore of a whole instance[^backup-go] [^restore-go] |
| `internal/store` (`dump.go`) | a dump of every table from one snapshot and loading it into an empty database[^dump-go] |
| `internal/control` (`backups.go`, `backuprun.go`, `backuperrors.go`) | places, schedule, retention, runs, the recovery key, the loop that runs due backups[^control-backups] [^control-backuprun] |
| `cmd/owncms` (`backup.go`, `restore.go`) | `owncms backup init\|run\|list\|prune\|check\|forget` and `owncms restore`[^cmd-backup] |

What a snapshot holds and how it is stored: [Backup format](/concepts/backup-format.md).
Where this differs from OwnMail: [Backups as in OwnMail, with a dump of their own](/decisions/backups-dump.md).

# In the administration

Rows `backup_targets` (settings JSON, secrets sealed under
`owncms:backup-target:<id>`, the repository id, schedule, retention,
`due_from`), `backup_runs` (newest 100 per place) and `backup_keys` (one
row, the recovery key sealed under `owncms:backup:recovery-key`, and
whether someone confirmed it is kept safe). Every operation needs a person
signed in with a password who administers all sites (`needSession` +
`needInstanceAdmin`), also reading: a place receives every site's data and
the secret key. There are no MCP tools for backups.

`Service.Run` starts `runBackups` when `Config.DataDir` is set: every
minute (or at once after "back up now") it runs what is asked for, then the
place whose scheduled time passed longest ago; one at a time. A scheduled
slot counts as taken only when its backup ended, so one cut off by a stop
runs after the next start. After each backup the place's retention prunes.
Progress lives in memory. Errors are sorted into codes and told in plain
words; the technical text goes to the server log with secrets scrubbed.
The daily times are on the server's clock (`TZ`); `next_run` carries the
server's offset, and the web interface shows it as it is, marked "server
time", not moved to the browser's time zone. Sizes for people are written
by `control.SizeText` ("642 KB", "3.4 MB", steps of 1024), in the activity
log and on the command line, the same as `formatSize` in the web interface.

The recovery key is made with the first place and handed out (in the
answer of adding a place, and by `GET /api/backups/recovery-key`, each time
in the activity log) until `POST /api/backups/recovery-key/confirm`.

# Restore

`owncms restore` takes the lock of the data directory, checks the snapshot
(parts, files are files, no links) and that nothing is in the way
(`secret.key`, `owncms.db` and journals, a non-empty `media/`, a database
with rows), then writes the key and the media below an `os.Root`, and the
database: the SQLite file as it is, or loaded with `store.Load` after
`control.New` declared the tables of the sign-in (`Prepare`). A SQLite file
restored with `-database` is copied into Postgres through a dump; a dump
restored without `-database` goes into a new SQLite file.

# Tests

`internal/backup/repo` brings OwnMail's tests, including the known vectors
of format version 1. `internal/backup` covers the media part (variants and
temporary files left out, links reported) and restores of both database
forms; `internal/store` dumps and loads between SQLite and Postgres both
ways; `internal/control` covers places, the recovery key, runs, schedules
and permissions on every database, and backups to MinIO and SFTP with
depot's test services. `cmd/owncms` (`TestBackupRoundTrip`) backs up an
instance with a site, an entry, an image and the secret key from the API,
restores it on the command line into an empty directory (and Postgres
database), starts OwnCMS on it and reads the content, the image and the
sign-in back, on SQLite and on Postgres.[^wiki]

[^repo-go]: internal/backup/repo/repo.go
[^target-go]: internal/target/target.go
[^backup-go]: internal/backup/backup.go
[^restore-go]: internal/backup/restore.go
[^dump-go]: internal/store/dump.go
[^control-backups]: internal/control/backups.go
[^control-backuprun]: internal/control/backuprun.go
[^cmd-backup]: cmd/owncms/backup.go and restore.go
[^wiki]: wiki Backups
