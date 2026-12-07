package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ownlabs-dev/ablage"
	"golang.org/x/text/unicode/norm"
)

// Full-text search over entries. internal/control says what text an entry
// is found by (SearchDoc, per language, for its draft and its published
// values) and passes it with every write of the entry; the store keeps it
// in search_docs in the same transaction as the entry, so the index never
// differs from the entries.
//
// search_docs is an ordinary ablage table; each database searches it its
// own way, the one place with SQL of OwnCMS's own:
//
//   - SQLite: an FTS5 table search_fts (no copy of the text, rowid = num)
//     kept up to date by triggers on search_docs, ranked with bm25.
//   - Postgres: a generated tsvector column doc on search_docs ("simple"
//     configuration, the title weighted A, the rest B) with a GIN index,
//     ranked with ts_rank.
//   - memory (tests): the rows are matched in Go.
//
// Words are made the same way for all three by SearchTerms: lowercase,
// accents removed, letters and digits only. A query matches entries that
// have every word of it, each as a word or the start of one ("hand"
// finds "handbook"), so the databases find the same entries; only the
// order among entries that match equally well may differ.

// SearchDoc is the text an entry is found by in one language, for its
// draft or (Published) its published values.
type SearchDoc struct {
	Lang      string
	Published bool
	Title     string
	Body      string
}

const (
	// maxTermRunes: longer words are not indexed (encoded data, not words).
	maxTermRunes = 64
	// maxIndexBytes bounds the words of one document kept in the index.
	maxIndexBytes = 200_000
	// MaxSearchScan bounds how many matching documents a search looks at;
	// the total of a search is at most this.
	MaxSearchScan = 1000
	// titleWeight is how much more a word in the title counts.
	titleWeight = 10
)

// SearchTerms splits text into the words search works with: lowercase,
// without accents, made of letters, marks and digits; words longer than
// maxTermRunes are left out.
func SearchTerms(text string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() == 0 {
			return
		}
		w := norm.NFC.String(b.String())
		if utf8.RuneCountInString(w) <= maxTermRunes {
			out = append(out, w)
		}
		b.Reset()
	}
	for _, r := range norm.NFD.String(text) {
		switch {
		case unicode.Is(unicode.Mn, r):
			// accents (after NFD) are dropped: "café" is "cafe"
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsNumber(r) || unicode.IsMark(r):
			b.WriteRune(unicode.ToLower(r))
		default:
			flush()
		}
	}
	flush()
	return out
}

// indexText is the words of text as stored in search_docs.
func indexText(text string) string {
	s := strings.Join(SearchTerms(text), " ")
	if len(s) > maxIndexBytes {
		s = s[:maxIndexBytes]
		if i := strings.LastIndexByte(s, ' '); i > 0 {
			s = s[:i]
		}
	}
	return s
}

// prepareSearch creates what the database searches with beside
// search_docs (see above). It runs after Migrate, outside a transaction.
func (s *Store) prepareSearch(ctx context.Context) error {
	switch s.dialect {
	case "sqlite":
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE name = 'search_fts'`).Scan(&n); err != nil {
			return err
		}
		stmts := []string{
			// contentless: the text is in search_docs already.
			`CREATE VIRTUAL TABLE IF NOT EXISTS search_fts USING fts5(title, body, content='', contentless_delete=1,
				tokenize='unicode61 remove_diacritics 0', prefix='2 3')`,
			`CREATE TRIGGER IF NOT EXISTS search_docs_fts_insert AFTER INSERT ON search_docs BEGIN
				INSERT INTO search_fts (rowid, title, body) VALUES (new.num, new.title, new.body); END`,
			`CREATE TRIGGER IF NOT EXISTS search_docs_fts_delete AFTER DELETE ON search_docs BEGIN
				DELETE FROM search_fts WHERE rowid = old.num; END`,
			`CREATE TRIGGER IF NOT EXISTS search_docs_fts_update AFTER UPDATE ON search_docs BEGIN
				DELETE FROM search_fts WHERE rowid = old.num;
				INSERT INTO search_fts (rowid, title, body) VALUES (new.num, new.title, new.body); END`,
		}
		if n == 0 {
			// A new index over rows that exist already.
			stmts = append(stmts, `INSERT INTO search_fts (rowid, title, body) SELECT num, title, body FROM search_docs`)
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, q := range stmts {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
		return tx.Commit()
	case "postgres":
		for _, q := range []string{
			`ALTER TABLE search_docs ADD COLUMN IF NOT EXISTS doc tsvector GENERATED ALWAYS AS (
				setweight(to_tsvector('simple'::regconfig, title), 'A') || setweight(to_tsvector('simple'::regconfig, body), 'B')) STORED`,
			`CREATE INDEX IF NOT EXISTS search_docs_doc_gin ON search_docs USING gin (doc)`,
		} {
			if _, err := s.db.ExecContext(ctx, q); err != nil {
				return err
			}
		}
	}
	return nil
}

// writeSearch replaces the search documents of the entry row, inside the
// transaction of its change: none while it is archived or in the bin,
// published ones only while it is published.
func (s *Store) writeSearch(ctx context.Context, r repos, row entryRow, docs []SearchDoc) error {
	if _, err := r.search.DeleteWhere(ctx, ablage.Eq("entry_id", row.ID)); err != nil {
		return err
	}
	if row.DeletedAt != nil || row.Archived {
		return nil
	}
	for _, d := range docs {
		if d.Published && row.Published == nil {
			continue
		}
		title, body := indexText(d.Title), indexText(d.Body)
		if title == "" && body == "" {
			continue
		}
		doc := searchDocRow{EntryID: row.ID, SiteID: row.SiteID, TypeID: row.TypeID, Lang: d.Lang, Published: d.Published,
			Title: title, Body: body, Num: rand.Int64N(1 << 62)}
		if err := r.search.Create(ctx, &doc); err != nil {
			return err
		}
	}
	return nil
}

// IndexEntries replaces the search documents of entries (each with its
// Search set), e.g. to build the index of entries written before there
// was one. Entries that are gone are skipped.
func (s *Store) IndexEntries(ctx context.Context, entries []Entry) error {
	return s.tx(ctx, func(r repos) error {
		for _, e := range entries {
			row, err := r.entries.WithDeleted().Get(ctx, e.ID)
			if err != nil {
				if errors.Is(err, ablage.ErrNotFound) {
					continue
				}
				return err
			}
			if err := s.writeSearch(ctx, r, row, e.Search); err != nil {
				return err
			}
		}
		return nil
	})
}

// SearchIndexEmpty: there are no search documents at all.
func (s *Store) SearchIndexEmpty(ctx context.Context) (bool, error) {
	_, err := s.r.search.First(ctx, ablage.Query{})
	if errors.Is(err, ablage.ErrNotFound) {
		return true, nil
	}
	return false, err
}

// SearchQuery is a search over the entries of a site. Terms come from
// SearchTerms; every one must match. Published searches the published
// values, else the drafts. TypeID and Langs narrow it (empty for all).
type SearchQuery struct {
	SiteID    string
	Terms     []string
	TypeID    string
	Langs     []string
	Published bool
	Limit     int
	Offset    int
}

// SearchHit is an entry found, in the language it matched best in. Rank
// is higher for a better match; it compares hits of one search only.
type SearchHit struct {
	EntryID string
	Lang    string
	Rank    float64
	// InTitle: every word is in the title.
	InTitle bool
}

// docMatch is a search document that matches, as the database answers.
type docMatch struct {
	entryID, lang, title string
	rank                 float64
}

// Search finds entries: one hit per entry, the best first (entries whose
// title has every word, then by rank), one page of them and how many
// there are (at most MaxSearchScan).
func (s *Store) Search(ctx context.Context, q SearchQuery) ([]SearchHit, int64, error) {
	if len(q.Terms) == 0 {
		return []SearchHit{}, 0, nil
	}
	var matches []docMatch
	var err error
	switch s.dialect {
	case "sqlite":
		matches, err = s.searchSQLite(ctx, q)
	case "postgres":
		matches, err = s.searchPostgres(ctx, q)
	default:
		matches, err = s.searchMemory(ctx, q)
	}
	if err != nil {
		return nil, 0, err
	}
	hits := make([]SearchHit, len(matches))
	for i, m := range matches {
		hits[i] = SearchHit{EntryID: m.entryID, Lang: m.lang, Rank: m.rank, InTitle: hasAll(strings.Fields(m.title), q.Terms)}
	}
	slices.SortStableFunc(hits, func(a, b SearchHit) int {
		if a.InTitle != b.InTitle {
			if a.InTitle {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.Rank, a.Rank), strings.Compare(a.EntryID, b.EntryID), strings.Compare(a.Lang, b.Lang))
	})
	seen := map[string]bool{}
	best := hits[:0]
	for _, h := range hits {
		if !seen[h.EntryID] {
			seen[h.EntryID] = true
			best = append(best, h)
		}
	}
	total := int64(len(best))
	lo := min(max(q.Offset, 0), len(best))
	hi := len(best)
	if q.Limit > 0 {
		hi = min(lo+q.Limit, len(best))
	}
	return slices.Clone(best[lo:hi]), total, nil
}

// hasAll: every term is a word of words or the start of one.
func hasAll(words, terms []string) bool {
	for _, t := range terms {
		if !slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(w, t) }) {
			return false
		}
	}
	return true
}

// countPrefixed counts the words that start with t.
func countPrefixed(words []string, t string) int {
	n := 0
	for _, w := range words {
		if strings.HasPrefix(w, t) {
			n++
		}
	}
	return n
}

// cleanTerms keeps the terms that are words as SearchTerms makes them, so
// nothing else ever reaches a query.
func cleanTerms(terms []string) []string {
	var out []string
	for _, t := range terms {
		if w := SearchTerms(t); len(w) == 1 && w[0] == t {
			out = append(out, t)
		}
	}
	return out
}

func (s *Store) searchMemory(ctx context.Context, q SearchQuery) ([]docMatch, error) {
	where := []ablage.Cond{ablage.Eq("site_id", q.SiteID), ablage.Eq("published", q.Published)}
	if q.TypeID != "" {
		where = append(where, ablage.Eq("type_id", q.TypeID))
	}
	if len(q.Langs) > 0 {
		where = append(where, ablage.In("lang", q.Langs...))
	}
	rows, err := s.r.search.Find(ctx, ablage.Query{Where: ablage.And(where...)})
	if err != nil {
		return nil, err
	}
	var out []docMatch
	for _, r := range rows {
		title, body := strings.Fields(r.Title), strings.Fields(r.Body)
		all := append(slices.Clone(title), body...)
		if !hasAll(all, q.Terms) {
			continue
		}
		rank := 0
		for _, t := range q.Terms {
			rank += titleWeight*countPrefixed(title, t) + countPrefixed(body, t)
		}
		out = append(out, docMatch{entryID: r.EntryID, lang: r.Lang, title: r.Title, rank: float64(rank)})
	}
	slices.SortFunc(out, func(a, b docMatch) int { return cmp.Compare(b.rank, a.rank) })
	return out[:min(len(out), MaxSearchScan)], nil
}

func (s *Store) searchSQLite(ctx context.Context, q SearchQuery) ([]docMatch, error) {
	terms := cleanTerms(q.Terms)
	if len(terms) == 0 {
		return nil, nil
	}
	// Each term quoted (it holds letters and digits only) and searched as
	// the start of a word; FTS5 ANDs them.
	parts := make([]string, len(terms))
	for i, t := range terms {
		parts[i] = `"` + t + `"*`
	}
	stmt := `SELECT d.entry_id, d.lang, d.title, -bm25(search_fts, ` + fmt.Sprint(titleWeight) + `.0, 1.0)
		FROM search_fts JOIN search_docs d ON d.num = search_fts.rowid
		WHERE search_fts MATCH ? AND d.site_id = ? AND d.published = ?`
	published := 0 // as ablage stores bools in SQLite
	if q.Published {
		published = 1
	}
	args := []any{strings.Join(parts, " "), q.SiteID, published}
	return s.searchSQL(ctx, stmt, args, q)
}

func (s *Store) searchPostgres(ctx context.Context, q SearchQuery) ([]docMatch, error) {
	terms := cleanTerms(q.Terms)
	if len(terms) == 0 {
		return nil, nil
	}
	// to_tsquery with each term (letters and digits only) as a prefix,
	// ANDed: websearch_to_tsquery and plainto_tsquery know no prefixes.
	parts := make([]string, len(terms))
	for i, t := range terms {
		parts[i] = t + ":*"
	}
	stmt := `SELECT d.entry_id, d.lang, d.title, ts_rank(d.doc, q.q)
		FROM search_docs d, to_tsquery('simple'::regconfig, $1) AS q(q)
		WHERE d.doc @@ q.q AND d.site_id = $2 AND d.published = $3`
	args := []any{strings.Join(parts, " & "), q.SiteID, q.Published}
	return s.searchSQL(ctx, stmt, args, q)
}

// searchSQL adds the filters by type and language to stmt and runs it.
func (s *Store) searchSQL(ctx context.Context, stmt string, args []any, q SearchQuery) ([]docMatch, error) {
	arg := func(v any) string {
		args = append(args, v)
		if s.dialect == "postgres" {
			return fmt.Sprintf("$%d", len(args))
		}
		return "?"
	}
	if q.TypeID != "" {
		stmt += ` AND d.type_id = ` + arg(q.TypeID)
	}
	if len(q.Langs) > 0 {
		phs := make([]string, len(q.Langs))
		for i, l := range q.Langs {
			phs[i] = arg(l)
		}
		stmt += ` AND d.lang IN (` + strings.Join(phs, ", ") + `)`
	}
	stmt += ` ORDER BY 4 DESC, 1 LIMIT ` + fmt.Sprint(MaxSearchScan)
	rows, err := s.db.QueryContext(ctx, stmt, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []docMatch
	for rows.Next() {
		var m docMatch
		var rank sql.NullFloat64
		if err := rows.Scan(&m.entryID, &m.lang, &m.title, &rank); err != nil {
			return nil, err
		}
		m.rank = rank.Float64
		out = append(out, m)
	}
	return out, rows.Err()
}
