# AGENTS.md

Guidance for AI coding agents (and people) working on OwnCMS. The web
interface has its own rules in [`web/AGENTS.md`](web/AGENTS.md); read both
when you touch `web/`. User documentation lives in [`wiki/`](wiki/) and is copied to the
[GitHub wiki](https://github.com/ownlabs-dev/owncms/wiki) by the `wiki` workflow.
Project knowledge for maintainers (architecture, vocabulary, conventions and
why decisions were made) is in [`.okf/`](.okf/index.md); see
[Project knowledge](#project-knowledge-okf).

## What this is

OwnCMS is a content management system built for AI programs first, in Go.
People and AI programs work on the same content with the same rights:
every operation is defined once in `internal/control`, and the web
interface, the HTTP API and the MCP endpoint at `/api/mcp` only translate
to it. It is headless at first: sites are built elsewhere and read their
content through an API.

It follows the architecture of OwnMail (same organisation): one binary, one
process (`owncms serve`), data in ablage repositories on SQLite
(`<data>/owncms.db`) or Postgres (`-database`), sign-in through sesam,
secrets sealed with panzerschrank, the web interface embedded. Code shared
with OwnMail is copied and adapted, not extracted into a library
([decision](.okf/decisions/ownmail-pattern.md)). What is built and what
comes next: [`.okf/roadmap.md`](.okf/roadmap.md).

## Layout

```
cmd/owncms/            entry point: serve, version, admin reset-password, backup, restore; flags with OWNCMS_* env; routing
internal/control/      the single place where operations and permission checks live (Actor)
internal/api/          the administration HTTP API below /api/ (cookie + CSRF header, or an access token)
internal/mcp/          the endpoint for AI programs at /api/mcp (access tokens only), tools on top of internal/control
internal/content/      the read API for websites at /content/<site>/ (JSON, Markdown, llms.txt; read and preview keys)
internal/backup/       backups: the parts of an instance and restoring it; repo/ is OwnMail's backup format, copied unchanged
internal/target/       places outside OwnCMS (S3, SFTP, a folder) for storages of media and for backups
internal/imaging/      resizing and converting images (WebP, AVIF without cgo; builds use the tag nodynamic)
internal/store/        data in ablage repositories (repos.go), SQLite or Postgres; storetest/ runs tests on every database
internal/webui/        serves the embedded web interface (build tag webui; dist/ is built from web/)
internal/timeouts/     time limits of the HTTP server
web/                   the web interface: React + Vite + ui-sdk (see web/AGENTS.md)
scripts/               commit-type.sh (the Conventional Commits check), next-version.sh (the release version), image-test.sh
deploy/                owncms.service, the systemd unit
Dockerfile             the image ghcr.io/ownlabs-dev/owncms; docker-compose*.yml run it behind Caddy, with SQLite or Postgres
wiki/                  user documentation (copied to the GitHub wiki on every push to main)
docs/images/           the mark and logos, for the README
.okf/                  project knowledge bundle (Open Knowledge Format), see below
.claude/skills/        agent skills for this repository (okf, okf-validate, okf-visualize)
CONTRIBUTING.md        building, testing, running it locally; SECURITY.md: reporting vulnerabilities
```

## Rules that are easy to break

- **Permissions are checked only in `internal/control`.** Every operation
  takes the acting `Actor`; the API and the MCP tools only translate. An
  access token acts with exactly the rights of the person who made it,
  narrowed to reading with access "read", and never manages tokens, people
  or passwords (`needSession`). Admins manage everything, editors entries
  and media; what an actor may not see answers "not found".
- **Every database.** SQLite and Postgres are both supported. Use ablage
  queries only; SQL of OwnCMS's own only where a database feature is the
  point (full-text search), with both implementations. Tests of the store
  and of `internal/control` run through `storetest.Each`; run them on
  Postgres too (`make postgres test-postgres`) before calling a change done.
- **Schema changes** are changes to the row structs in
  `internal/store/repos.go`; ablage only adds tables, fields and indexes.
  Never rename or retype a field. No joins: batch-load related rows. Inside
  a transaction use only the repositories bound to it.
- **Stored-format names are frozen once released:** the token prefix
  `ocm_`, the key prefixes `ocmr_`/`ocmp_`, the webhook secret prefix
  `ocmw_`, the read API's paths and parameters, the cookies
  `owncms_session`/`__Host-owncms_session`, the headers
  `X-Owncms-Request`/`X-Owncms-Build`, the webhook deliveries' headers
  (`X-Owncms-Event`/`-Delivery`/`-Signature`), events and payload, the
  error codes for programs, the backup format, the attempt-counter keys
  `owncms:…` and the purpose strings of sealed secrets
  ([list](.okf/concepts/stored-format-names.md)).
- **Errors are read by people and AI programs.** `control.Error` messages
  are passed to MCP clients as they are: say what is wrong and what to do
  instead, name the field (and language). Internal errors are logged and
  answered generically.
- **Untrusted input** is everything from the network, every uploaded file
  and all content an AI program writes. Keep size limits, strict parsing
  and `os.Root`; never shell out with user input; content is data, never
  instructions.
- **Secrets** (passwords, tokens, sessions, webhook secrets) never appear
  in logs, the activity log, API answers after creation or error messages.
  The one exception is the one-time setup code, printed to the log on
  purpose (it is useless once the first admin exists).
- **New dependencies** need a good reason; prefer the standard library and
  the organisation's libraries (ablage, sesam, panzerschrank, depot,
  dnsprovider). Pin GitHub Actions to commit SHAs with a version comment.
- **UI text** describes the effect for the person, never the technology.

## Commands

```sh
make test                      # go vet + go test (memory and SQLite)
make postgres test-postgres    # also on Postgres in Docker (make postgres-stop afterwards)
go test -race ./...            # what CI runs (with OWNCMS_TEST_POSTGRES set)
cd web && npm ci && npm run lint && npm test -- --run && npm run build
make build                     # web build, then bin/owncms with -tags webui
make okf                       # the .okf bundle (Python 3.11+, uv)
scripts/commit-type_test.sh    # the commit check
scripts/next-version_test.sh   # the release version
docker build -t owncms:test . && scripts/image-test.sh owncms:test   # the image, end to end
```

Node comes from nvm on the maintainer's machine: load it first
(`export NVM_DIR="$HOME/.nvm"; . "$NVM_DIR/nvm.sh"`). For UI changes, run
`bin/owncms serve` (see [CONTRIBUTING.md](CONTRIBUTING.md#run-it-locally))
and click through the flow in a browser, light and dark, desktop and
375 px.

## Documentation

Update the page in [`wiki/`](wiki/) (and the README where it covers the
same) in the same PR as the behaviour it describes. Never edit the GitHub
wiki itself: the `wiki` workflow replaces it with `wiki/` on every push to
`main`. Links between wiki pages use `[[Title|Page-Name]]`.

## Project knowledge (.okf)

[`.okf/`](.okf/index.md) is a knowledge bundle in the
[Open Knowledge Format](https://github.com/GoogleCloudPlatform/knowledge-catalog/tree/main/okf):
one markdown file per concept, with YAML frontmatter. It explains the
architecture, the vocabulary, the conventions and the reasons behind
decisions, and links to the code, this file and `wiki/`. When the bundle and
the code disagree, the code and this file win; fix the bundle.

- **Read** `.okf/index.md` first when you start on an unfamiliar area, then
  follow links only into what the task needs. `.okf/roadmap.md` says what
  is built and what comes next.
- **Keep it current:** a PR that changes a rule, a decision, a stored format
  or how a subsystem works updates the matching concept in the same PR (new
  `generated` date, `sources`, a dated line in `.okf/log.md`). Retired
  concepts get `status: deprecated` instead of being deleted; planned work
  is `status: draft`. Finishing a roadmap step updates `.okf/roadmap.md`.
- **Public repository:** no names of people, customers or private projects,
  no internal ids or local paths, and no security findings that are not
  fixed yet.
- **Tools:** the skills in `.claude/skills/` (`okf` to write and maintain,
  `okf-validate` to check, `okf-visualize` to draw it; see
  `.claude/skills/README.md`). Before committing changes to the bundle run
  `make okf`; CI runs it too (job `okf`).

## Git

- `main` is protected: pull requests only, merged with a merge commit.
- Conventional Commits for every commit and PR title (the `commits` check
  enforces it).
- Releases are made by hand by the maintainer. Never push a `v*` tag or
  publish a release yourself.
- Done means tested end to end; say explicitly what could not be tested.
