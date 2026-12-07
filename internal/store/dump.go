package store

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/ownlabs-dev/ablage"
	"github.com/ownlabs-dev/ablage/sqlstore"
)

// A dump of the database is every row of every table in one consistent
// snapshot, as JSON lines; it is the part of a backup that holds a
// Postgres database (internal/backup) and can be loaded into an empty
// database of either kind. It goes through ablage only, so it needs no
// program of the database's (pg_dump) and works on every database ablage
// supports.
//
// The format is part of the backup format and frozen (see the knowledge
// bundle, concepts/backup-format.md); a change needs a design review:
//
//	{"format":"owncms-database-dump","version":1,"tables":[{"name":"users","fields":[{"name":"id","type":"string","nullable":false},…]},…]}
//	{"table":"users","row":{"id":"…","email":"…",…}}
//	…
//	{"end":{"rows":123}}
//
// Tables come in the order their references need (a table after those it
// refers to), each table's rows by id. Values by type: string, int and
// float as JSON strings and numbers, bool, time as RFC 3339 with
// nanoseconds in UTC, bytes as standard base64, json as it is; null for
// NULL.

const (
	dumpFormat  = "owncms-database-dump"
	dumpVersion = 1
	// dumpPage is how many rows are read at once.
	dumpPage = 500
)

type dumpHeader struct {
	Format  string      `json:"format"`
	Version int         `json:"version"`
	Tables  []dumpTable `json:"tables"`
}

type dumpTable struct {
	Name   string      `json:"name"`
	Fields []dumpField `json:"fields"`
}

type dumpField struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
}

type dumpLine struct {
	Table string                     `json:"table,omitempty"`
	Row   map[string]json.RawMessage `json:"row,omitempty"`
	End   *dumpEnd                   `json:"end,omitempty"`
}

type dumpEnd struct {
	Rows int64 `json:"rows"`
}

var dumpTypes = map[ablage.Type]string{ablage.String: "string", ablage.Int: "int", ablage.Float: "float",
	ablage.Bool: "bool", ablage.Time: "time", ablage.Bytes: "bytes", ablage.JSON: "json"}

func dumpTypeOf(name string) (ablage.Type, bool) {
	for t, n := range dumpTypes {
		if n == name {
			return t, true
		}
	}
	return 0, false
}

// ErrNotEmpty means a dump was to be loaded into a database that holds
// data.
var ErrNotEmpty = errors.New("the database is not empty")

// tables returns every table declared on the store, each after those it
// references: OwnCMS's, sesam's and those of sesam's plugins that
// internal/control set up on it.
func (s *Store) tables() ([]ablage.Table, error) {
	return s.st.(*catalogStore).Tables()
}

// Dump writes every row of the database to w (see the format above), from
// one consistent snapshot while OwnCMS keeps running: on Postgres in a
// transaction that sees the database as it was when it began (repeatable
// read, on a connection of its own), on SQLite in a transaction (which
// holds the write lock while it runs; backups of SQLite copy the file
// instead). It returns how many rows it wrote.
func (s *Store) Dump(ctx context.Context, w io.Writer) (int64, error) {
	tables, err := s.tables()
	if err != nil {
		return 0, err
	}
	src := s.st
	if s.pgDSN != "" {
		db, err := snapshotDB(s.pgDSN)
		if err != nil {
			return 0, err
		}
		defer db.Close()
		ss, err := sqlstore.New(db, sqlstore.Postgres)
		if err != nil {
			return 0, err
		}
		if err := ss.Declare(tables...); err != nil {
			return 0, err
		}
		src = ss
	}
	head := dumpHeader{Format: dumpFormat, Version: dumpVersion}
	for _, t := range tables {
		dt := dumpTable{Name: t.Name, Fields: []dumpField{{Name: "id", Type: "string"}}}
		for _, f := range t.Fields {
			dt.Fields = append(dt.Fields, dumpField{Name: f.Name, Type: dumpTypes[f.Type], Nullable: f.Nullable})
		}
		head.Tables = append(head.Tables, dt)
	}
	bw := bufio.NewWriterSize(w, 1<<16)
	enc := json.NewEncoder(bw)
	enc.SetEscapeHTML(false)
	var rows int64
	err = src.Tx(ctx, func(tx ablage.Store) error {
		if err := enc.Encode(head); err != nil {
			return err
		}
		for i, t := range tables {
			last := ""
			for {
				q := ablage.Query{OrderBy: []ablage.Order{ablage.Asc("id")}, Limit: dumpPage}
				if last != "" {
					q.Where = ablage.Gt("id", last)
				}
				page, err := tx.Find(ctx, t.Name, q)
				if err != nil {
					return fmt.Errorf("read %s: %w", t.Name, err)
				}
				for _, r := range page {
					line := dumpLine{Table: t.Name, Row: map[string]json.RawMessage{}}
					for _, f := range head.Tables[i].Fields {
						v, err := encodeValue(r[f.Name])
						if err != nil {
							return fmt.Errorf("%s.%s: %w", t.Name, f.Name, err)
						}
						line.Row[f.Name] = v
					}
					if err := enc.Encode(line); err != nil {
						return err
					}
					rows++
					last, _ = r["id"].(string)
				}
				if len(page) < dumpPage {
					break
				}
			}
		}
		return enc.Encode(dumpLine{End: &dumpEnd{Rows: rows}})
	})
	if err != nil {
		return rows, err
	}
	return rows, bw.Flush()
}

// snapshotDB connects to Postgres for one dump: every transaction on it
// is read-only and sees the database as it was when it began.
func snapshotDB(dsn string) (*sql.DB, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.RuntimeParams["default_transaction_isolation"] = "repeatable read"
	cfg.RuntimeParams["default_transaction_read_only"] = "on"
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(1)
	return db, nil
}

func encodeValue(v any) (json.RawMessage, error) {
	switch x := v.(type) {
	case nil:
		return json.RawMessage("null"), nil
	case time.Time:
		return json.Marshal(x.UTC().Format(time.RFC3339Nano))
	case []byte:
		return json.Marshal(base64.StdEncoding.EncodeToString(x))
	case json.RawMessage:
		if !json.Valid(x) {
			return nil, errors.New("not valid JSON")
		}
		return x, nil
	case string, int64, float64, bool:
		return json.Marshal(x)
	}
	return nil, fmt.Errorf("unexpected value of type %T", v)
}

func decodeValue(t ablage.Type, raw json.RawMessage) (any, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	switch t {
	case ablage.String:
		var s string
		err := json.Unmarshal(raw, &s)
		return s, err
	case ablage.Int:
		return strconv.ParseInt(string(raw), 10, 64)
	case ablage.Float:
		return strconv.ParseFloat(string(raw), 64)
	case ablage.Bool:
		var b bool
		err := json.Unmarshal(raw, &b)
		return b, err
	case ablage.Time:
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		return time.Parse(time.RFC3339Nano, s)
	case ablage.Bytes:
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		return base64.StdEncoding.Strict().DecodeString(s)
	case ablage.JSON:
		return json.RawMessage(slices.Clone(raw)), nil
	}
	return nil, errors.New("unknown type")
}

// Load reads a dump into the database, which must be empty (ErrNotEmpty
// otherwise), in one transaction: a dump that is damaged or cut off loads
// nothing. Tables the dump has but this OwnCMS does not know (of a
// sign-in plugin not set up here) are created as the dump describes them;
// a field this OwnCMS does not know means the dump is of a newer version
// and is refused. Fields the dump does not have get their default. It
// returns how many rows it loaded.
func (s *Store) Load(ctx context.Context, r io.Reader) (int64, error) {
	known, err := s.tables()
	if err != nil {
		return 0, err
	}
	dec := json.NewDecoder(bufio.NewReaderSize(io.LimitReader(r, 1<<40), 1<<16))
	var head dumpHeader
	if err := dec.Decode(&head); err != nil {
		return 0, fmt.Errorf("the database dump is damaged: %w", err)
	}
	if head.Format != dumpFormat {
		return 0, errors.New("this is not a database dump of OwnCMS")
	}
	if head.Version != dumpVersion {
		return 0, fmt.Errorf("the database dump has format version %d, which this OwnCMS does not know; use a newer OwnCMS", head.Version)
	}
	types := map[string]map[string]ablage.Type{}
	var declare []ablage.Table
	for _, dt := range head.Tables {
		if _, dup := types[dt.Name]; dup {
			return 0, fmt.Errorf("the database dump names the table %s twice", dt.Name)
		}
		have := slices.IndexFunc(known, func(t ablage.Table) bool { return t.Name == dt.Name })
		fields := map[string]ablage.Type{}
		var add ablage.Table
		add.Name = dt.Name
		for _, f := range dt.Fields {
			typ, ok := dumpTypeOf(f.Type)
			if !ok {
				return 0, fmt.Errorf("the database dump has a field %s.%s of an unknown type", dt.Name, f.Name)
			}
			if have >= 0 {
				cur, ok := known[have].Field(f.Name)
				if !ok || cur.Type != typ {
					return 0, fmt.Errorf("the database dump has a field %s.%s this OwnCMS does not know; it was made by a newer version, use that one", dt.Name, f.Name)
				}
			} else if f.Name != "id" {
				add.Fields = append(add.Fields, ablage.Field{Name: f.Name, Type: typ, Nullable: f.Nullable})
			}
			fields[f.Name] = typ
		}
		types[dt.Name] = fields
		if have < 0 {
			declare = append(declare, add)
		}
	}
	if len(declare) > 0 {
		if err := s.st.Declare(declare...); err != nil {
			return 0, err
		}
		if err := s.st.Migrate(ctx); err != nil {
			return 0, err
		}
	}
	if err := s.CheckEmpty(ctx); err != nil {
		return 0, err
	}
	var rows int64
	err = s.st.Tx(ctx, func(tx ablage.Store) error {
		for {
			var line dumpLine
			if err := dec.Decode(&line); err != nil {
				if errors.Is(err, io.EOF) {
					return errors.New("the database dump is cut off")
				}
				return fmt.Errorf("the database dump is damaged: %w", err)
			}
			if line.End != nil {
				if line.End.Rows != rows {
					return fmt.Errorf("the database dump is damaged: it says %d rows but holds %d", line.End.Rows, rows)
				}
				if dec.More() {
					return errors.New("the database dump is damaged: data after its end")
				}
				return nil
			}
			fields, ok := types[line.Table]
			if !ok {
				return fmt.Errorf("the database dump has a row of the table %q it does not describe", line.Table)
			}
			row := ablage.Row{}
			for name, raw := range line.Row {
				typ, ok := fields[name]
				if !ok {
					return fmt.Errorf("the database dump has a value of %s.%s it does not describe", line.Table, name)
				}
				v, err := decodeValue(typ, raw)
				if err != nil {
					return fmt.Errorf("the database dump has a bad value of %s.%s: %w", line.Table, name, err)
				}
				row[name] = v
			}
			if err := tx.Insert(ctx, line.Table, row); err != nil {
				return fmt.Errorf("load a row of %s: %w", line.Table, err)
			}
			rows++
		}
	})
	if err != nil {
		return 0, err
	}
	return rows, nil
}

// Postgres tells whether the data is in Postgres (else SQLite, or memory
// in tests).
func (s *Store) Postgres() bool { return s.pgDSN != "" }

// File is the file of a SQLite database ("" for Postgres and memory).
func (s *Store) File() string { return s.file }

// CheckEmpty answers ErrNotEmpty when a table of the database holds rows.
func (s *Store) CheckEmpty(ctx context.Context) error {
	tables, err := s.tables()
	if err != nil {
		return err
	}
	for _, t := range tables {
		n, err := s.st.Count(ctx, t.Name, ablage.All)
		if err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("%w: the table %s holds rows", ErrNotEmpty, t.Name)
		}
	}
	return nil
}
