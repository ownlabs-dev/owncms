.PHONY: web build test fuzz test-postgres postgres postgres-stop okf

# Node comes from nvm on the maintainer's machine, so load it first.
web:
	@bash -c 'export NVM_DIR="$$HOME/.nvm"; [ -s "$$NVM_DIR/nvm.sh" ] && . "$$NVM_DIR/nvm.sh"; cd web && { [ -d node_modules ] || npm ci; } && npm run build'

# The binary with the web interface built in. VERSION is what
# "owncms version" and the administration show.
VERSION ?= dev
build: web
	go build -tags "webui nodynamic" -ldflags "-X main.version=$(VERSION)" -o bin/owncms ./cmd/owncms

# Memory and SQLite.
test:
	go vet ./... && go test ./...

# The schema parser, for a minute (FUZZTIME=5m for longer).
FUZZTIME ?= 1m
fuzz:
	go test ./internal/schema -run '^$$' -fuzz FuzzParse -fuzztime $(FUZZTIME)

# Also Postgres: start one with "make postgres" first.
PG_DSN := postgres://postgres@localhost:55432/postgres?sslmode=disable
test-postgres:
	OWNCMS_TEST_POSTGRES='$(PG_DSN)' go test -race ./...

postgres:
	docker run -d --rm --name owncms-pg -e POSTGRES_HOST_AUTH_METHOD=trust -p 127.0.0.1:55432:5432 postgres:18-alpine
	@until docker exec owncms-pg pg_isready -U postgres >/dev/null 2>&1; do sleep 1; done

postgres-stop:
	docker stop owncms-pg

okf:
	uv run .claude/skills/okf-validate/scripts/okf_validate.py .okf --strict
