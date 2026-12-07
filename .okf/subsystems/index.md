# Subsystems

* [Control](control.md) - internal/control, the single place of OwnCMS's operations, with sign-in, tokens and the activity log.
* [Store](store-ablage.md) - The data in typed ablage repositories on SQLite or Postgres, with sesam's tables in the same store.
* [Schemas of content types](schema.md) - internal/schema, the fields of a content type, checking schemas and entry values, and the JSON Schema for AI programs; no database.
* [Endpoint for AI programs](mcp.md) - The MCP endpoint at /api/mcp, stateless, access tokens only, tools on top of internal/control.
* [Media](media.md) - Images and files of a site, content in the data directory or on S3/SFTP storages with sealed keys, checked by their content, used by medium fields, delivered by the read API with variants.
* [Search](search.md) - Full-text search over entries, per language and for drafts and published values apart, kept in search_docs in the entry's transaction; FTS5 on SQLite, a tsvector with a GIN index on Postgres, Go in the memory store.
* [Read API for websites](read-api.md) - internal/content at /content/<site>/, published content as JSON, Markdown per entry and llms.txt, read keys and preview keys, ETags.
* [Backups](backups.md) - Encrypted, incremental backups of a whole instance to S3, SFTP or a folder, on a schedule or on demand, and restoring an instance on the command line; adapted from OwnMail.
* [Webhooks](webhooks.md) - Addresses of a site called with a signed POST when entries are published, unpublished, archived, deleted or restored; events recorded in the change's transaction, sent by a background loop with retries.
* [Web interface](web-ui.md) - The administration at /admin/, a React app embedded in the binary with the build tag webui.
* [Image and releases](image-and-releases.md) - The container image, the compose files with Caddy and Postgres, the systemd unit, and releases made by hand with the version from Conventional Commits.
* [Updates](updates.md) - Looking for new releases, the Updates page, and installing them with the update container or a deploy hook, going back if the new version does not start.
