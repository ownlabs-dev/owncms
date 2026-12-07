package store

import (
	"context"
	"errors"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// ContentType is a kind of content of a site (a page, an article, a
// product) with the schema of its fields as JSON.
type ContentType struct {
	ID          string
	SiteID      string
	Key         string
	Name        string
	Description string
	Schema      string
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

var (
	errTypeNotFound = notFoundf("content type not found")
	errTypeChanged  = conflictf("someone else changed the content type in the meantime; load it again and repeat the change")
)

func typeOf(r contentTypeRow) ContentType {
	return ContentType{ID: r.ID, SiteID: r.SiteID, Key: r.Key, Name: r.Name, Description: r.Description, Schema: r.Schema,
		Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

// CreateContentType stores a new content type of a site.
func (s *Store) CreateContentType(ctx context.Context, t ContentType) (ContentType, error) {
	now := s.now()
	row := contentTypeRow{SiteID: t.SiteID, Key: t.Key, Name: t.Name, Description: t.Description, Schema: t.Schema,
		CreatedAt: now, UpdatedAt: now}
	if err := s.r.types.Create(ctx, &row); err != nil {
		if errors.Is(err, ablage.ErrReference) {
			return ContentType{}, errSiteNotFound
		}
		return ContentType{}, dup(err, conflictf("the site has a content type with the key %q already", t.Key))
	}
	return typeOf(row), nil
}

// ContentTypes lists the content types of a site by name.
func (s *Store) ContentTypes(ctx context.Context, siteID string) ([]ContentType, error) {
	rows, err := s.r.types.Find(ctx, ablage.Query{Where: ablage.Eq("site_id", siteID),
		OrderBy: []ablage.Order{ablage.Asc("name"), ablage.Asc("key")}})
	if err != nil {
		return nil, err
	}
	out := make([]ContentType, len(rows))
	for i, r := range rows {
		out[i] = typeOf(r)
	}
	return out, nil
}

// ContentType returns the content type of a site with the key.
func (s *Store) ContentType(ctx context.Context, siteID, key string) (ContentType, error) {
	row, err := s.r.types.First(ctx, ablage.Query{Where: ablage.And(ablage.Eq("site_id", siteID), ablage.Eq("key", key))})
	if err != nil {
		return ContentType{}, missing(err, errTypeNotFound)
	}
	return typeOf(row), nil
}

// DeleteContentType removes a content type (and, once there are entries,
// its entries).
func (s *Store) DeleteContentType(ctx context.Context, id string) error {
	n, err := s.r.types.DeleteWhere(ctx, ablage.Eq("id", id))
	if err != nil {
		return err
	}
	if n == 0 {
		return errTypeNotFound
	}
	return nil
}

// ContentTypeByID returns a content type of a site by id.
func (s *Store) ContentTypeByID(ctx context.Context, siteID, id string) (ContentType, error) {
	if id == "" {
		return ContentType{}, errTypeNotFound
	}
	row, err := s.r.types.Get(ctx, id)
	if err != nil {
		return ContentType{}, missing(err, errTypeNotFound)
	}
	if row.SiteID != siteID {
		return ContentType{}, errTypeNotFound
	}
	return typeOf(row), nil
}

// UpdateContentTypeAndEntries saves a changed content type together with
// its entries whose values were fitted to the new schema, each with a
// revision (c), in one transaction. The search documents of the entries
// and of those in reindex (their Search, for the new schema) are replaced
// in it too.
func (s *Store) UpdateContentTypeAndEntries(ctx context.Context, t ContentType, entries, reindex []Entry, c Change) (ContentType, error) {
	var out ContentType
	err := s.tx(ctx, func(r repos) error {
		row, err := r.types.Get(ctx, t.ID)
		if err != nil {
			return missing(err, errTypeNotFound)
		}
		if row.Version != t.Version {
			return errTypeChanged
		}
		row.Name, row.Description, row.Schema, row.UpdatedAt = t.Name, t.Description, t.Schema, s.now()
		if err := r.types.Replace(ctx, &row); err != nil {
			if errors.Is(err, ablage.ErrStale) {
				return errTypeChanged
			}
			return err
		}
		for _, e := range entries {
			er, err := r.entries.WithDeleted().Get(ctx, e.ID)
			if err != nil {
				return missing(err, errEntryNotFound)
			}
			er.Draft, er.Published = e.Draft, nil
			if e.Published != "" {
				p := e.Published
				er.Published = &p
			}
			if err := r.entries.WithDeleted().Replace(ctx, &er); err != nil {
				return err
			}
			if err := s.writeSearch(ctx, r, er, e.Search); err != nil {
				return err
			}
			if err := s.addRevision(ctx, r, er, c); err != nil {
				return err
			}
		}
		for _, e := range reindex {
			er, err := r.entries.WithDeleted().Get(ctx, e.ID)
			if err != nil {
				return missing(err, errEntryNotFound)
			}
			if er.TypeID != t.ID {
				return errEntryNotFound
			}
			if err := s.writeSearch(ctx, r, er, e.Search); err != nil {
				return err
			}
		}
		out = typeOf(row)
		return nil
	})
	return out, err
}
