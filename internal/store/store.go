// Package store keeps OwnCMS's data: the people who sign in to the
// administration, their access tokens and the activity log (sites, content
// types, entries and revisions follow). It knows nothing about
// permissions; internal/control decides who may do what.
//
// The data lives in typed ablage repositories (github.com/ownlabs-dev/ablage)
// on SQLite (OpenSQLite, owncms.db in the data directory) or Postgres
// (OpenPostgres), or in memory for tests (New with a memstore). Both
// databases are supported from the start and CI runs the tests on both.
// There are no joins: related rows are loaded in one batch per relation and
// merged in Go. Ids are strings.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/ownlabs-dev/ablage"
	"github.com/ownlabs-dev/ablage/sqlstore"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver
	_ "modernc.org/sqlite"             // registers the "sqlite" driver (pure Go, no cgo)
)

// Store is OwnCMS's database.
type Store struct {
	// db is the database behind st; nil for a store from New. pgDSN is
	// the address of a Postgres database (for Dump).
	db    *sql.DB
	pgDSN string
	// dialect is "sqlite" or "postgres", "" for a store from New: search
	// is the one place with SQL of OwnCMS's own (search.go).
	dialect string
	// file is the SQLite database's file ("" for others).
	file string
	st   ablage.Store // a *catalogStore
	r    repos
	// Now is the clock for created_at and similar fields.
	Now func() time.Time
}

// sqliteDSN are the SQLite settings of every connection. Opening the
// database is one of the few places outside ablage: the pragmas belong to
// the connection, not to a repository.
//
//   - foreign_keys(1): ablage relies on the database for references.
//   - busy_timeout, journal_mode(WAL), synchronous(NORMAL): the usual
//     settings for one process writing.
//   - _txlock=immediate: every transaction takes the write lock when it
//     begins, so a transaction that reads and then writes (count, then
//     insert) never fails upgrading its lock.
const sqliteDSN = "?_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_txlock=immediate"

// OpenSQLite opens (or creates) the SQLite database at file and brings its
// schema up to date.
func OpenSQLite(file string) (*Store, error) {
	// Create the file ourselves so it never exists with wider permissions.
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()
	if err := os.Chmod(file, 0o600); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", file+sqliteDSN)
	if err != nil {
		return nil, err
	}
	// One connection: every write and every transaction is serialized
	// inside the process and none of them can fail with "database is
	// locked". The rule that comes with it: inside a transaction only its
	// own store is used (repos.with(tx)), never the outer one, or the call
	// waits for the one connection forever. The memory store used in tests
	// holds one lock per transaction and fails the same way, so tests catch
	// a violation.
	db.SetMaxOpenConns(1)
	s, err := open(db, sqlstore.SQLite, file)
	if err != nil {
		return nil, err
	}
	s.file = file
	return s, nil
}

// OpenPostgres connects to the Postgres database at dsn
// (postgres://user:password@host:5432/name?sslmode=...) and brings its
// schema up to date. Several OwnCMS processes must not share one database
// yet: background work assumes it is the only one.
func OpenPostgres(dsn string) (*Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to Postgres: %w", err)
	}
	db.SetMaxOpenConns(10)
	s, err := open(db, sqlstore.Postgres, "Postgres")
	if err != nil {
		return nil, err
	}
	s.pgDSN = dsn
	return s, nil
}

func open(db *sql.DB, d sqlstore.Dialect, name string) (*Store, error) {
	ss, err := sqlstore.New(db, d)
	if err != nil {
		db.Close()
		return nil, err
	}
	cs := &catalogStore{Store: ss}
	s := &Store{db: db, dialect: d.String(), st: cs, Now: time.Now}
	if s.r, err = newRepos(cs); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.st.Migrate(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate %s: %w", name, err)
	}
	if err := s.prepareSearch(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("prepare search on %s: %w", name, err)
	}
	return s, nil
}

// New returns a store on st, e.g. memstore.New() in tests. It declares the
// tables and migrates st.
func New(st ablage.Store) (*Store, error) {
	cs := &catalogStore{Store: st}
	s := &Store{st: cs, Now: time.Now}
	var err error
	if s.r, err = newRepos(cs); err != nil {
		return nil, err
	}
	if err := s.st.Migrate(context.Background()); err != nil {
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

// tx runs fn in one transaction with the repositories bound to it.
func (s *Store) tx(ctx context.Context, fn func(r repos) error) error {
	return s.st.Tx(ctx, func(tx ablage.Store) error { return fn(s.r.with(tx)) })
}

// now is the time for created_at and similar fields. They keep whole
// seconds.
func (s *Store) now() time.Time { return unix(s.Now().Unix()) }

func unix(t int64) time.Time { return time.Unix(t, 0).UTC() }

// seconds drops the fraction of a time, as the store keeps whole seconds.
func seconds(t time.Time) time.Time { return unix(t.Unix()) }

func secondsPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := seconds(*t)
	return &v
}

// byCreation is the order of rows "as they were created": by created_at,
// then id.
var byCreation = []ablage.Order{ablage.Asc("created_at"), ablage.Asc("id")}

// dup turns ablage's ErrDuplicate into the store's own error.
func dup(err error, mine error) error {
	if errors.Is(err, ablage.ErrDuplicate) {
		return mine
	}
	return err
}

// missing turns ablage's ErrNotFound into the store's own error.
func missing(err error, mine error) error {
	if errors.Is(err, ablage.ErrNotFound) {
		return mine
	}
	return err
}
