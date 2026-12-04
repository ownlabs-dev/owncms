package store

import (
	"context"
	"errors"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// Medium is an image or file of a site; Alt is the JSON of its
// alternative text per language.
type Medium struct {
	ID        string
	SiteID    string
	Name      string
	Type      string
	Size      int64
	Width     int
	Height    int
	Hash      string
	Blob      string
	Alt       string
	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy string
	UpdatedBy string
	// Storage is the id of the storage the content is in; "" is the data
	// directory.
	Storage string
}

var (
	errMediumNotFound = notFoundf("image or file not found")
	errMediumChanged  = conflictf("someone else changed the image or file in the meantime; load it again and repeat the change")
)

func mediumOf(r mediumRow) Medium {
	return Medium{ID: r.ID, SiteID: r.SiteID, Name: r.Name, Type: r.Type, Size: r.Size, Width: r.Width, Height: r.Height,
		Hash: r.Hash, Blob: r.Blob, Alt: r.Alt, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		CreatedBy: r.CreatedBy, UpdatedBy: r.UpdatedBy, Storage: r.Storage}
}

// CreateMedium stores a new medium; ID, Version and the times are set
// here.
func (s *Store) CreateMedium(ctx context.Context, m Medium) (Medium, error) {
	now := s.now()
	row := mediumRow{SiteID: m.SiteID, Name: m.Name, Type: m.Type, Size: m.Size, Width: m.Width, Height: m.Height,
		Hash: m.Hash, Blob: m.Blob, Alt: m.Alt, CreatedAt: now, UpdatedAt: now, CreatedBy: m.CreatedBy, UpdatedBy: m.CreatedBy, Storage: m.Storage}
	if err := s.r.media.Create(ctx, &row); err != nil {
		if errors.Is(err, ablage.ErrReference) {
			return Medium{}, errSiteNotFound
		}
		return Medium{}, err
	}
	return mediumOf(row), nil
}

// Medium returns a medium of a site.
func (s *Store) Medium(ctx context.Context, siteID, id string) (Medium, error) {
	if id == "" {
		return Medium{}, errMediumNotFound
	}
	row, err := s.r.media.Get(ctx, id)
	if err != nil {
		return Medium{}, missing(err, errMediumNotFound)
	}
	if row.SiteID != siteID {
		return Medium{}, errMediumNotFound
	}
	return mediumOf(row), nil
}

// MediaFilter selects media of a site: Images only images, Files only
// the others.
type MediaFilter struct {
	SiteID string
	Images bool
	Files  bool
	Limit  int
	Offset int
}

// Media lists media of a site, the newest first, and how many match.
func (s *Store) Media(ctx context.Context, f MediaFilter) ([]Medium, int64, error) {
	where := ablage.Eq("site_id", f.SiteID)
	switch {
	case f.Images:
		where = ablage.And(where, ablage.Prefix("type", "image/"))
	case f.Files:
		where = ablage.And(where, ablage.Not(ablage.Prefix("type", "image/")))
	}
	n, err := s.r.media.Count(ctx, where)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.r.media.Find(ctx, ablage.Query{Where: where, OrderBy: []ablage.Order{ablage.Desc("created_at"), ablage.Desc("id")},
		Limit: f.Limit, Offset: f.Offset})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Medium, len(rows))
	for i, r := range rows {
		out[i] = mediumOf(r)
	}
	return out, n, nil
}

// MediaByID returns the media of a site with the ids.
func (s *Store) MediaByID(ctx context.Context, siteID string, ids []string) ([]Medium, error) {
	if len(ids) == 0 {
		return []Medium{}, nil
	}
	rows, err := s.r.media.Find(ctx, ablage.Query{Where: ablage.And(ablage.Eq("site_id", siteID), ablage.In("id", ids...))})
	if err != nil {
		return nil, err
	}
	out := make([]Medium, len(rows))
	for i, r := range rows {
		out[i] = mediumOf(r)
	}
	return out, nil
}

// MediaBlobs returns the blob names of every medium of a site, for
// removing them with the site.
func (s *Store) MediaBlobs(ctx context.Context, siteID string) ([]string, error) {
	rows, err := s.r.media.Find(ctx, ablage.Query{Where: ablage.Eq("site_id", siteID)})
	if err != nil {
		return nil, err
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Blob
	}
	return out, nil
}

// UpdateMedium changes a medium's name and alternative text if its
// version is still m.Version.
func (s *Store) UpdateMedium(ctx context.Context, m Medium) (Medium, error) {
	var out mediumRow
	err := s.tx(ctx, func(r repos) error {
		cur, err := r.media.Get(ctx, m.ID)
		if err != nil {
			return missing(err, errMediumNotFound)
		}
		if cur.Version != m.Version {
			return errMediumChanged
		}
		cur.Name, cur.Alt, cur.UpdatedBy, cur.UpdatedAt = m.Name, m.Alt, m.UpdatedBy, s.now()
		if err := r.media.Replace(ctx, &cur); err != nil {
			if errors.Is(err, ablage.ErrStale) {
				return errMediumChanged
			}
			return missing(err, errMediumNotFound)
		}
		out = cur
		return nil
	})
	if err != nil {
		return Medium{}, err
	}
	return mediumOf(out), nil
}

// DeleteMedium removes a medium of a site.
func (s *Store) DeleteMedium(ctx context.Context, siteID, id string) error {
	n, err := s.r.media.DeleteWhere(ctx, ablage.And(ablage.Eq("id", id), ablage.Eq("site_id", siteID)))
	if err != nil {
		return err
	}
	if n == 0 {
		return errMediumNotFound
	}
	return nil
}
