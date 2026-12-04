<!-- Title: Conventional Commits, e.g. "feat(backup): keep monthly backups longer". Every commit on main must follow it too. -->

Closes #

## What changes

## How it was tested

- [ ] `gofmt`, `go vet ./...` and `go test -race ./...` (if Go changed; `make postgres test-postgres` for the store and control)
- [ ] `npm run lint`, `npm test -- --run`, `npm run build` in `web/` (if the web app changed)
- [ ] Tried in the running server: `make build` and `bin/owncms serve` (UI, API, MCP)
- [ ] Docs in `docs/`, README and `.okf` updated where they describe this (`okf_validate.py .okf --strict`)

## Not tested / open questions
