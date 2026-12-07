---
type: Concept
title: Backup format
description: How a backup is stored at a place and which parts a snapshot of an OwnCMS instance holds; frozen once released, changes need a design review.
tags: [backups, stored-format, compatibility]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T09:00:00Z }
sources:
  - id: repo-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/backup/repo/repo.go
    title: internal/backup/repo/repo.go
  - id: backup-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/backup/backup.go
    title: internal/backup/backup.go
  - id: dump-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/store/dump.go
    title: internal/store/dump.go
---

# Frozen

Backups outlive the program that made them: a backup from today must
restore with every later OwnCMS. Everything on this page is a stored
format. **A change needs a design review** (an issue that says why, how old
backups keep restoring, and a new version number where the old one cannot
hold it), and it is added to [Stored-format names](/concepts/stored-format-names.md).

# At a place

Format version 1 of `internal/backup/repo`, copied unchanged from OwnMail,
which took it from an earlier program; its strings keep that program's name
(`ownpanel-backup`), and `testdata/v1` with the known-vector tests pins
it.[^repo-go]

| Name | What |
|------|------|
| `config` | `{"format":"ownpanel-backup","version":1,"id":…,"key":…}`: the data key sealed under the recovery key |
| `objects/<2 hex>/<64 hex>` | chunks of files (at most 8 MiB) and pages of the file lists, each sealed under its name |
| `snapshots/<UTC time>-<16 hex>` | the manifest of one backup, sealed |
| `locks/<32 hex>` | a writer's lock |

The recovery key: 32 random bytes as 11 groups of 5 characters with a
check sum. HKDF derives the seal, naming and page keys from the data key;
the PAX record `OWNPANEL.skipped` reports files a producer left out.

# The parts of an OwnCMS snapshot

| Part | What |
|------|------|
| `owncms.db` | the SQLite database, a copy made with `VACUUM INTO` |
| `owncms-db.jsonl` | instead of `owncms.db` for any other database (Postgres): the dump below |
| `secret.key` | the panzerschrank key of the data directory |
| `media/` | the data directory's media folder, without variants of images (`<blob>-w<width>.<ext>`, `<blob>-full.<ext>`) and depot's temporary files (`.depot-…`) |

A snapshot has exactly one of the two database parts and `secret.key`; a
restore ignores parts it does not know and names them. Media on S3/SFTP
storages are not in a snapshot.[^backup-go]

# The database dump

JSON lines: a header `{"format":"owncms-database-dump","version":1,"tables":[{"name","fields":[{"name","type","nullable"}]}]}`,
then `{"table":…,"row":{…}}` per row (tables in reference order, rows by
id), then `{"end":{"rows":n}}`. Types are ablage's: `string`, `int`,
`float`, `bool`, `time` (RFC 3339 with nanoseconds, UTC), `bytes` (standard
base64), `json` (as it is); `null` for NULL. Loading refuses an unknown
version, a field this OwnCMS does not know (a newer dump) and a cut-off
dump; fields the dump lacks get their default, tables it has but this
OwnCMS did not declare are created from the header.[^dump-go]

[^repo-go]: internal/backup/repo/repo.go
[^backup-go]: internal/backup/backup.go
[^dump-go]: internal/store/dump.go
