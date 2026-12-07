<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/owncms-icon-light.svg">
  <img src="docs/images/owncms-icon-dark.svg" alt="" width="64" height="64">
</picture>

# OwnCMS

A content management system built for AI programs first — in one Go
program, on your own server.

> **Early stage.** OwnCMS is being built in the open. Today it keeps sites,
> content types and entries with their history, images and files, gives AI
> programs tools for all of it and websites a read API with search and
> webhooks; it runs from a Docker image or as a single binary, with
> backups and updates from the administration. Next: rendering sites
> itself, mails and sign-in for AI programs without a token
> ([roadmap](.okf/roadmap.md)).

## Why OwnCMS

- **AI programs are first-class users.** Every action in the administration
  is also a tool for AI programs over the Model Context Protocol, with the
  same rights as the person whose access token they use, and every change is
  recorded with the program's name.
- **Your content model, understood by the model.** You define content types
  with their fields; AI programs get a tool per type that tells them exactly
  which fields exist and what they accept.
- **Nothing gets lost.** Every save is a revision with who, why and when,
  with a comparison and undo.
- **Headless.** Build your site with any framework and read published
  content as JSON or Markdown, with an `llms.txt` per site; drafts through
  a preview key ([how](https://github.com/ownlabs-dev/owncms/wiki/Reading-Content)).
- **One program.** One binary with its web interface built in, on SQLite in
  a data directory or on Postgres, with encrypted, incremental
  [backups](https://github.com/ownlabs-dev/owncms/wiki/Backups) to object
  storage, SFTP or a folder.

## Quick start with Docker

On a server with Docker, with the name pointed at it:

```sh
curl -fsSLO https://raw.githubusercontent.com/ownlabs-dev/owncms/main/docker-compose.yml
printf 'OWNCMS_DOMAIN=cms.example.com\nOWNCMS_ACME_EMAIL=you@example.com\n' > .env
docker compose up -d
docker compose logs owncms | grep setup_code
```

Open `https://cms.example.com/admin/` and create the first administrator
with the setup code. Caddy in front gets the certificate; with Postgres,
without Docker, or behind your own proxy: the wiki pages
[Docker](https://github.com/ownlabs-dev/owncms/wiki/Docker) and
[systemd](https://github.com/ownlabs-dev/owncms/wiki/systemd).

## Quick start (from source)

You need Go (the version in [`go.mod`](go.mod)) and Node.js.

```sh
make build
bin/owncms serve -data ./data -listen 127.0.0.1:8080
```

Open <http://localhost:8080/admin/> and create the first administrator with
the setup code from the log. With Postgres instead of SQLite:

```sh
bin/owncms serve -data ./data -database 'postgres://user:password@localhost:5432/owncms?sslmode=disable'
```

All flags: [Reference](https://github.com/ownlabs-dev/owncms/wiki/Reference).

## AI programs (MCP)

Make an access token in the administration under **Access tokens**, then
connect your AI program to `https://<your server>/api/mcp` with the header
`Authorization: Bearer ocm_…`. For Claude Code:

```sh
claude mcp add --transport http owncms https://cms.example.com/api/mcp \
  --header "Authorization: Bearer ocm_…"
```

## Documentation

- [Wiki](https://github.com/ownlabs-dev/owncms/wiki): using and running OwnCMS
- [CONTRIBUTING.md](CONTRIBUTING.md): building, testing, running it locally
- [AGENTS.md](AGENTS.md): the rules for people and AI coding agents
- [.okf/](.okf/index.md): architecture, decisions and the roadmap
- [SECURITY.md](SECURITY.md): reporting a vulnerability

## License

[AGPL-3.0](LICENSE).
