---
type: Decision
title: Backups as in OwnMail, with a dump of their own
description: OwnCMS copies OwnMail's backup format unchanged, shares the settings of places with its storages, backs Postgres up as a dump through ablage instead of pg_dump, and leaves media on external storages out.
tags: [decision, backups, postgres]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T09:00:00Z }
---

# Decision

* **The format is OwnMail's**, copied unchanged (`internal/backup/repo`),
  with its tests and known vectors. The restore, the run loop, the error
  codes and the command line are adapted from OwnMail; see
  [Built on the OwnMail pattern](/decisions/ownmail-pattern.md).
* **One package for places** (`internal/target`): the settings, checks and
  opening that storages for media had copied from OwnMail's backup targets
  serve the places for backups too, and the command line's settings file
  keeps OwnMail's field names. No third copy.
* **Postgres as a dump of OwnCMS's own** (`store.Dump`/`store.Load`), not
  `pg_dump`: every table declared on the store, read through ablage in one
  read-only repeatable-read transaction on a connection of its own. SQLite
  keeps OwnMail's `VACUUM INTO` copy of the file.
* **Media on S3/SFTP storages are not backed up.** They stay at their
  provider, and a restored instance reaches them with the keys in its
  database. The Backups page counts them; the wiki tells to protect them at
  the provider.
* **No choice of parts** and no places with backups of another server: a
  backup always holds the database, the key and the media.
* **People only**: managing and reading backups needs a password sign-in
  and all sites (no access tokens, no MCP tools), stricter than OwnMail,
  where tokens may start a backup.

# Why

`pg_dump` would have to match the server's major version and be in the
image (#14), and needs a second program on every host; the dump through
ablage works on every database ablage supports, needs only OwnCMS's own
rights, is consistent while OwnCMS writes, and lets a restore move an
instance between SQLite and Postgres. Its cost: a large database is dumped
in full each time (deduplication helps only for unchanged stretches).

Copying media from external storages into backups would make every backup
read everything from the provider and a restore write it back to a place
that usually still holds it; providers keep their own versions and copies.

# Consequences

* The dump format joins the frozen [Backup format](/concepts/backup-format.md).
* A field removed from OwnCMS's rows would make old dumps fail to load;
  ablage only adds fields anyway.
