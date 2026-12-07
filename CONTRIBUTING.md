# Contributing to OwnCMS

Thanks for wanting to help. A few things make it easier for everyone:

- **Open an issue first** for anything bigger than a small fix, so we can
  agree on the approach before you spend time on it. Changes to stored
  formats (table and field names, token and cookie names, sealed secrets)
  always need a design discussion on an issue first.
- **Read [AGENTS.md](AGENTS.md).** It has the rules that are easy to break
  (where permissions are checked, what must never be renamed, how untrusted
  input and secrets are handled, that everything works on SQLite and
  Postgres), for people and AI coding agents alike. The web interface has
  its own in [web/AGENTS.md](web/AGENTS.md).
- **Conventional Commits** for every commit and the pull request title
  (`feat: …`, `fix: …`, `docs: …`); the `commits` check enforces it.
- **Docs in the same pull request:** update the page in [`wiki/`](wiki/)
  that describes the behaviour you change, and the matching concept in
  [`.okf/`](.okf/index.md) when a rule, a decision or how a subsystem works
  changes (see [AGENTS.md](AGENTS.md#project-knowledge-okf)).
- **Text in the interface** says what something does for the person, not
  which technology is behind it.
- Security problems go through [SECURITY.md](SECURITY.md), never a public
  issue.

## Build and test

You need Go (the version in [`go.mod`](go.mod)), Node.js for the web
interface, and Docker for the tests on Postgres.

```sh
make test                      # go vet + go test on memory and SQLite
make postgres test-postgres    # the same on Postgres too; make postgres-stop afterwards
cd web && npm ci && npm run lint && npm test -- --run && npm run build
make build                     # web build, then bin/owncms with the web interface built in
make okf                       # the .okf bundle (Python 3.11+, uv)
```

`make build` builds the web interface into `internal/webui/dist` and then
`bin/owncms` with the build tags `webui` (embeds it) and `nodynamic` (the
image encoders never load a system library). A plain
`go build ./cmd/owncms` leaves the web interface out and answers a short
note instead.

### Storages on real servers

The tests of storages on S3 and SFTP run against MinIO and an SFTP server
when the `DEPOT_TEST_*` variables of depot's test services are set, and are
skipped otherwise. depot's `scripts/test-services.sh` starts them (MinIO is
built from source the first time, the SFTP server runs in Docker):

```sh
eval "$(bash "$(go env GOMODCACHE)"/github.com/ownlabs-dev/depot@v0.3.0/scripts/test-services.sh start)"
curl --aws-sigv4 "aws:amz:$DEPOT_TEST_S3_REGION:s3" --user "$DEPOT_TEST_S3_ACCESS_KEY:$DEPOT_TEST_S3_SECRET_KEY" \
  -X PUT "$DEPOT_TEST_S3_ENDPOINT/$DEPOT_TEST_S3_BUCKET"    # the bucket, once
go test ./internal/control -run 'TestStoragesOnServers|TestBackupsOnServers' -v
```

## Run it locally

```sh
make build
bin/owncms serve -data /tmp/owncms-data -listen 127.0.0.1:8080
```

Open <http://localhost:8080/admin/> and create the first admin with the
setup code from the log, or use the API:

```sh
curl -c jar -X POST localhost:8080/api/setup \
  -d '{"code":"…","email":"you@example.com","password":"…"}'
H='X-Owncms-Request: 1'   # every changing request with a session needs it
curl -b jar -H "$H" -X POST localhost:8080/api/tokens -d '{"name":"Claude Code","access":"write"}'
```

Then try the endpoint for AI programs with the token:

```sh
curl -H 'Authorization: Bearer ocm_…' -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' localhost:8080/api/mcp \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"whoami","arguments":{}}}'
```

For changes to the web interface, click through the flow in a browser, in
light and dark, on a desktop width and at 375 px.

## Pull requests

- `main` is protected: pull requests only, merged with a merge commit.
- Fill in the pull request template; say what you tested end to end and
  what you could not test.
- Releases are made by the maintainer.

By contributing you agree that your contribution is licensed under the
[AGPL-3.0](LICENSE), like the rest of OwnCMS.
