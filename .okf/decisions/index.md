# Decisions

* [Built on the OwnMail pattern](ownmail-pattern.md) - OwnCMS takes OwnMail's architecture (one process, control/api/mcp with an actor, embedded web interface) and copies the parts it needs instead of sharing a library with it.
* [Reuse the organisation's libraries, extract nothing yet](reuse-libraries.md) - OwnCMS depends on ablage, sesam, panzerschrank, depot and dnsprovider; code shared with OwnMail is copied until it is clear what to extract.
* [Headless first](headless-first.md) - OwnCMS first delivers content through an API and MCP with a preview; rendering sites itself comes after version 1.
* [Content types are defined by people and AI programs](free-content-types.md) - Content types are not built in: each site defines its own with a field schema, and OwnCMS generates MCP tools per type from it.
* [Text as Markdown, components as typed blocks](markdown-and-blocks.md) - Running text is stored as Markdown; structured parts of a page are typed block fields with their own schema.
* [SQLite and Postgres from the start](sqlite-and-postgres.md) - OwnCMS runs on SQLite in the data directory or on Postgres, chosen with -database; CI tests both.
* [Native search per database](native-search.md) - Full-text search uses FTS5 on SQLite and tsvector on Postgres behind a small interface in OwnCMS, with no extra service.
* [Access tokens act with their person's rights](tokens-act-as-person.md) - An AI program with an access token can do exactly what its person can, narrowed only to reading with access read; there is no separate, weaker agent role.
* [Two roles: admin and editor](roles.md) - Admins manage sites, content types, people and settings; editors write and publish entries and media; both can be limited to some sites.
* [Sign-in with sesam](sesam-sign-in.md) - People sign in through sesam (users, sessions, attempt counters in auth_* tables); OwnCMS keeps its own cookie, request checks, attempt limits and permission checks.
* [Images without cgo](images-without-cgo.md) - Variants of images are encoded with gen2brain/webp (libwebp translated to Go) and gen2brain/avif (libavif in WebAssembly), not with cgo, so OwnCMS stays one static binary.
* [Backups as in OwnMail, with a dump of their own](backups-dump.md) - OwnCMS copies OwnMail's backup format unchanged, shares the settings of places with its storages, backs Postgres up as a dump through ablage instead of pg_dump, and leaves media on external storages out.
