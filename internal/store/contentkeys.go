package store

import (
	"context"
	"errors"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// ContentKey is a key a website reads a site's content with. Hash is the
// hex SHA-256 of the key; the key itself is never stored.
type ContentKey struct {
	ID         string
	SiteID     string
	Name       string
	Kind       string // "read" | "preview"
	Hash       string
	CreatedAt  time.Time
	CreatedBy  string
	LastUsedAt *time.Time
}

var errContentKeyNotFound = notFoundf("key not found")

func contentKeyOf(r contentKeyRow) ContentKey {
	return ContentKey{ID: r.ID, SiteID: r.SiteID, Name: r.Name, Kind: r.Kind, Hash: r.Hash, CreatedAt: r.CreatedAt,
		CreatedBy: r.CreatedBy, LastUsedAt: r.LastUsedAt}
}

// CreateContentKey stores a new key of a site; ID and CreatedAt are set
// here.
func (s *Store) CreateContentKey(ctx context.Context, k ContentKey) (ContentKey, error) {
	row := contentKeyRow{SiteID: k.SiteID, Name: k.Name, Kind: k.Kind, Hash: k.Hash, CreatedAt: s.now(), CreatedBy: k.CreatedBy}
	if err := s.r.keys.Create(ctx, &row); err != nil {
		if errors.Is(err, ablage.ErrReference) {
			return ContentKey{}, errSiteNotFound
		}
		return ContentKey{}, dup(err, conflictf("this key exists already"))
	}
	return contentKeyOf(row), nil
}

// ContentKeys lists the keys of a site in the order they were made.
func (s *Store) ContentKeys(ctx context.Context, siteID string) ([]ContentKey, error) {
	rows, err := s.r.keys.Find(ctx, ablage.Query{Where: ablage.Eq("site_id", siteID), OrderBy: byCreation})
	if err != nil {
		return nil, err
	}
	out := make([]ContentKey, len(rows))
	for i, r := range rows {
		out[i] = contentKeyOf(r)
	}
	return out, nil
}

// ContentKeyByHash returns the key with the hash.
func (s *Store) ContentKeyByHash(ctx context.Context, hash string) (ContentKey, error) {
	if hash == "" {
		return ContentKey{}, errContentKeyNotFound
	}
	row, err := s.r.keys.First(ctx, ablage.Query{Where: ablage.Eq("hash", hash)})
	if err != nil {
		return ContentKey{}, missing(err, errContentKeyNotFound)
	}
	return contentKeyOf(row), nil
}

// TouchContentKey records a use of a key.
func (s *Store) TouchContentKey(ctx context.Context, id string, at time.Time) error {
	return missing(s.r.keys.Patch(ctx, id, ablage.Row{"last_used_at": seconds(at)}), errContentKeyNotFound)
}

// DeleteContentKey removes a key of a site; a key of another site is not
// found.
func (s *Store) DeleteContentKey(ctx context.Context, siteID, id string) (ContentKey, error) {
	row, err := s.r.keys.Get(ctx, id)
	if err != nil {
		return ContentKey{}, missing(err, errContentKeyNotFound)
	}
	if row.SiteID != siteID {
		return ContentKey{}, errContentKeyNotFound
	}
	if _, err := s.r.keys.DeleteWhere(ctx, ablage.And(ablage.Eq("id", id), ablage.Eq("site_id", siteID))); err != nil {
		return ContentKey{}, err
	}
	return contentKeyOf(row), nil
}
