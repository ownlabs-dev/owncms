package store

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// Entry is an entry of a content type. Draft and Published are the JSON of
// its values; Published is "" while it is not published.
type Entry struct {
	ID          string
	SiteID      string
	TypeID      string
	Slug        string
	Draft       string
	Published   string
	Archived    bool
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	PublishedAt *time.Time
	CreatedBy   string
	UpdatedBy   string
	// DeletedAt is set while the entry is in the bin.
	DeletedAt *time.Time
	// Search is the text the entry is found by (not stored with the
	// entry): internal/control sets it on every write, and the store
	// replaces the entry's search documents with it in the same
	// transaction.
	Search []SearchDoc
}

var (
	errEntryNotFound = notFoundf("entry not found")
	errEntryChanged  = conflictf("someone else changed the entry in the meantime; load it again and repeat the change")
)

func entryOf(r entryRow) Entry {
	e := Entry{ID: r.ID, SiteID: r.SiteID, TypeID: r.TypeID, Slug: r.Slug, Draft: r.Draft, Archived: r.Archived,
		Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, PublishedAt: r.PublishedAt,
		CreatedBy: r.CreatedBy, UpdatedBy: r.UpdatedBy, DeletedAt: r.DeletedAt}
	if r.Published != nil {
		e.Published = *r.Published
	}
	return e
}

func rowOf(e Entry) entryRow {
	r := entryRow{ID: e.ID, Version: e.Version, SiteID: e.SiteID, TypeID: e.TypeID, Slug: e.Slug, Draft: e.Draft,
		Archived: e.Archived, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt, PublishedAt: secondsPtr(e.PublishedAt),
		CreatedBy: e.CreatedBy, UpdatedBy: e.UpdatedBy, DeletedAt: e.DeletedAt}
	if e.Published != "" {
		p := e.Published
		r.Published = &p
	}
	return r
}

func slugTaken(slug string) error {
	return conflictf("there is an entry with the short name %q already; choose another one", slug)
}

// CreateEntry stores a new entry with its first revision; ID, Version and
// the times are set here.
func (s *Store) CreateEntry(ctx context.Context, e Entry, c Change) (Entry, error) {
	now := s.now()
	e.CreatedAt, e.UpdatedAt = now, now
	if e.Published != "" {
		e.PublishedAt = &now
	}
	row := rowOf(e)
	row.ID, row.Version, row.DeletedAt = "", 0, nil
	err := s.tx(ctx, func(r repos) error {
		if err := r.entries.Create(ctx, &row); err != nil {
			if errors.Is(err, ablage.ErrReference) {
				return errTypeNotFound
			}
			return dup(err, slugTaken(e.Slug))
		}
		if err := s.writeSearch(ctx, r, row, e.Search); err != nil {
			return err
		}
		return s.addRevision(ctx, r, row, c)
	})
	if err != nil {
		return Entry{}, err
	}
	return entryOf(row), nil
}

// Entry returns an entry of a site by id, also one in the bin.
func (s *Store) Entry(ctx context.Context, siteID, id string) (Entry, error) {
	if id == "" {
		return Entry{}, errEntryNotFound
	}
	row, err := s.r.entries.WithDeleted().Get(ctx, id)
	if err != nil {
		return Entry{}, missing(err, errEntryNotFound)
	}
	if row.SiteID != siteID {
		return Entry{}, errEntryNotFound
	}
	return entryOf(row), nil
}

// EntryBySlug returns the entry of a content type with the slug (not one
// in the bin).
func (s *Store) EntryBySlug(ctx context.Context, typeID, slug string) (Entry, error) {
	row, err := s.r.entries.First(ctx, ablage.Query{Where: ablage.And(ablage.Eq("type_id", typeID), ablage.Eq("slug", slug))})
	if err != nil {
		return Entry{}, missing(err, errEntryNotFound)
	}
	return entryOf(row), nil
}

// EntryFilter selects entries of a content type for Entries.
type EntryFilter struct {
	TypeID string
	// Deleted lists the bin instead; Archived lists archived entries
	// instead of the others.
	Deleted  bool
	Archived bool
	// Published: only entries that are published.
	Published bool
	// Sort is the column to order by: "updated_at" (the default),
	// "created_at", "published_at" or "slug"; Asc orders from the lowest,
	// else from the highest.
	Sort   string
	Asc    bool
	Limit  int
	Offset int
}

// entrySorts are the columns entries can be ordered by.
var entrySorts = []string{"updated_at", "created_at", "published_at", "slug"}

// Entries lists entries of a content type in the order of f.Sort (the
// most recently changed first), and how many match in all.
func (s *Store) Entries(ctx context.Context, f EntryFilter) ([]Entry, int64, error) {
	if f.Sort == "" {
		f.Sort = "updated_at"
	}
	if !slices.Contains(entrySorts, f.Sort) {
		return nil, 0, invalidf("entries cannot be sorted by %q", f.Sort)
	}
	order := []ablage.Order{ablage.Desc(f.Sort), ablage.Desc("id")}
	if f.Asc {
		order = []ablage.Order{ablage.Asc(f.Sort), ablage.Asc("id")}
	}
	repo := s.r.entries
	where := ablage.And(ablage.Eq("type_id", f.TypeID), ablage.Eq("archived", f.Archived))
	if f.Deleted {
		repo = repo.WithDeleted()
		where = ablage.And(ablage.Eq("type_id", f.TypeID), ablage.NotNull("deleted_at"))
	}
	if f.Published {
		where = ablage.And(where, ablage.NotNull("published"))
	}
	n, err := repo.Count(ctx, where)
	if err != nil {
		return nil, 0, err
	}
	rows, err := repo.Find(ctx, ablage.Query{Where: where, OrderBy: order, Limit: f.Limit, Offset: f.Offset})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = entryOf(r)
	}
	return out, n, nil
}

// EntriesByID returns the entries of a site with the ids (not those in the
// bin), for checking references.
func (s *Store) EntriesByID(ctx context.Context, siteID string, ids []string) ([]Entry, error) {
	if len(ids) == 0 {
		return []Entry{}, nil
	}
	rows, err := s.r.entries.Find(ctx, ablage.Query{Where: ablage.And(ablage.Eq("site_id", siteID), ablage.In("id", ids...))})
	if err != nil {
		return nil, err
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = entryOf(r)
	}
	return out, nil
}

// AllEntries returns every entry of a content type, also those in the bin,
// for checking a change of its schema.
func (s *Store) AllEntries(ctx context.Context, typeID string) ([]Entry, error) {
	rows, err := s.r.entries.WithDeleted().Find(ctx, ablage.Query{Where: ablage.Eq("type_id", typeID)})
	if err != nil {
		return nil, err
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = entryOf(r)
	}
	return out, nil
}

// UpdateEntry replaces an entry (not one in the bin) if its version is
// still e.Version, and records the revision; otherwise it answers a
// conflict. UpdatedAt is set here.
func (s *Store) UpdateEntry(ctx context.Context, e Entry, c Change) (Entry, error) {
	var out entryRow
	err := s.tx(ctx, func(r repos) error {
		cur, err := r.entries.Get(ctx, e.ID)
		if err != nil {
			return missing(err, errEntryNotFound)
		}
		if cur.Version != e.Version {
			return errEntryChanged
		}
		row := rowOf(e)
		row.SiteID, row.TypeID, row.CreatedAt, row.CreatedBy, row.DeletedAt = cur.SiteID, cur.TypeID, cur.CreatedAt, cur.CreatedBy, nil
		row.UpdatedAt = s.now()
		if err := r.entries.Replace(ctx, &row); err != nil {
			if errors.Is(err, ablage.ErrStale) {
				return errEntryChanged
			}
			return missing(dup(err, slugTaken(e.Slug)), errEntryNotFound)
		}
		out = row
		if err := s.writeSearch(ctx, r, row, e.Search); err != nil {
			return err
		}
		return s.addRevision(ctx, r, row, c)
	})
	if err != nil {
		return Entry{}, err
	}
	return entryOf(out), nil
}

// DeleteEntry moves an entry to the bin and records it.
func (s *Store) DeleteEntry(ctx context.Context, id string, c Change) error {
	return s.tx(ctx, func(r repos) error {
		row, err := r.entries.Get(ctx, id)
		if err != nil {
			return missing(err, errEntryNotFound)
		}
		if _, err := r.entries.DeleteWhere(ctx, ablage.Eq("id", id)); err != nil {
			return err
		}
		if _, err := r.search.DeleteWhere(ctx, ablage.Eq("entry_id", id)); err != nil {
			return err
		}
		return s.addRevision(ctx, r, row, c)
	})
}

// RestoreEntry takes entry e out of the bin and records it, findable again
// by e.Search; it fails if another entry took its slug meanwhile.
func (s *Store) RestoreEntry(ctx context.Context, e Entry, c Change) error {
	return s.tx(ctx, func(r repos) error {
		if err := r.entries.Restore(ctx, e.ID); err != nil {
			return missing(dup(err, slugTaken(e.Slug)), errEntryNotFound)
		}
		row, err := r.entries.Get(ctx, e.ID)
		if err != nil {
			return missing(err, errEntryNotFound)
		}
		if err := s.writeSearch(ctx, r, row, e.Search); err != nil {
			return err
		}
		return s.addRevision(ctx, r, row, c)
	})
}

// PurgeEntries removes entries that went to the bin before the time for
// good, and returns how many.
func (s *Store) PurgeEntries(ctx context.Context, before time.Time) (int64, error) {
	rows, err := s.r.entries.WithDeleted().Find(ctx, ablage.Query{Where: ablage.Lt("deleted_at", seconds(before))})
	if err != nil {
		return 0, err
	}
	var n int64
	for _, r := range rows {
		if err := s.r.entries.Purge(ctx, r.ID); err != nil && !errors.Is(err, ablage.ErrNotFound) {
			return n, err
		}
		n++
	}
	return n, nil
}
