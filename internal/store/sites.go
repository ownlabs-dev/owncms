package store

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// Site is one website whose content OwnCMS keeps. Everything that belongs
// to a site later (content types, entries, media, webhooks) refers to it
// and goes with it.
type Site struct {
	ID string
	// Key names the site in addresses (/content/<key>/...); unique.
	Key  string
	Name string
	// Languages are language tags ("en", "de-CH"), DefaultLanguage one of
	// them.
	Languages       []string
	DefaultLanguage string
	// Public: published content can be read without a read key.
	Public    bool
	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

var errSiteNotFound = notFoundf("site not found")

func siteOf(r siteRow) Site {
	return Site{ID: r.ID, Key: r.Key, Name: r.Name, Languages: slices.Clone(r.Languages), DefaultLanguage: r.DefaultLanguage,
		Public: r.Public, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func siteKeyTaken(key string) error {
	return conflictf("there is a site with the key %q already; choose another key", key)
}

// CreateSite stores a new site; ID, Version and the times are set here.
func (s *Store) CreateSite(ctx context.Context, site Site) (Site, error) {
	now := s.now()
	row := siteRow{Key: site.Key, Name: site.Name, Languages: slices.Clone(site.Languages), DefaultLanguage: site.DefaultLanguage,
		Public: site.Public, CreatedAt: now, UpdatedAt: now}
	if err := s.r.sites.Create(ctx, &row); err != nil {
		return Site{}, dup(err, siteKeyTaken(site.Key))
	}
	return siteOf(row), nil
}

// Sites lists sites by name; ids nil means all of them, else only those.
func (s *Store) Sites(ctx context.Context, ids []string) ([]Site, error) {
	q := ablage.Query{OrderBy: []ablage.Order{ablage.Asc("name"), ablage.Asc("id")}}
	if ids != nil {
		if len(ids) == 0 {
			return []Site{}, nil
		}
		q.Where = ablage.In("id", ids...)
	}
	rows, err := s.r.sites.Find(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]Site, len(rows))
	for i, r := range rows {
		out[i] = siteOf(r)
	}
	return out, nil
}

// Site returns the site with the id.
func (s *Store) Site(ctx context.Context, id string) (Site, error) {
	if id == "" {
		return Site{}, errSiteNotFound
	}
	row, err := s.r.sites.Get(ctx, id)
	if err != nil {
		return Site{}, missing(err, errSiteNotFound)
	}
	return siteOf(row), nil
}

// SiteByKey returns the site with the key.
func (s *Store) SiteByKey(ctx context.Context, key string) (Site, error) {
	row, err := s.r.sites.First(ctx, ablage.Query{Where: ablage.Eq("key", key)})
	if err != nil {
		return Site{}, missing(err, errSiteNotFound)
	}
	return siteOf(row), nil
}

// UpdateSite replaces the changeable fields of a site if its version is
// still site.Version; otherwise someone else changed it in between and it
// answers a conflict.
func (s *Store) UpdateSite(ctx context.Context, site Site) (Site, error) {
	row, err := s.r.sites.Get(ctx, site.ID)
	if err != nil {
		return Site{}, missing(err, errSiteNotFound)
	}
	if row.Version != site.Version {
		return Site{}, errSiteChanged
	}
	row.Key, row.Name, row.Languages, row.DefaultLanguage, row.Public = site.Key, site.Name, slices.Clone(site.Languages), site.DefaultLanguage, site.Public
	row.UpdatedAt = s.now()
	if err := s.r.sites.Replace(ctx, &row); err != nil {
		if errors.Is(err, ablage.ErrStale) {
			return Site{}, errSiteChanged
		}
		return Site{}, missing(dup(err, siteKeyTaken(site.Key)), errSiteNotFound)
	}
	return siteOf(row), nil
}

var errSiteChanged = conflictf("someone else changed the site in the meantime; load it again and repeat the change")

// DeleteSite removes a site and everything that belongs to it.
func (s *Store) DeleteSite(ctx context.Context, id string) error {
	n, err := s.r.sites.DeleteWhere(ctx, ablage.Eq("id", id))
	if err != nil {
		return err
	}
	if n == 0 {
		return errSiteNotFound
	}
	return nil
}

// UserSites returns the sites of the users with the ids who work only on
// some sites, by user id.
func (s *Store) UserSites(ctx context.Context, userIDs ...string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(userIDs) == 0 {
		return out, nil
	}
	rows, err := s.r.userSites.Find(ctx, ablage.Query{Where: ablage.In("user_id", userIDs...)})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.UserID] = append(out[r.UserID], r.SiteID)
	}
	for id := range out {
		slices.Sort(out[id])
	}
	return out, nil
}

// SetUserSites makes the user work on all sites (sites nil) or only on the
// sites given (which must exist), in one transaction.
func (s *Store) SetUserSites(ctx context.Context, userID string, sites []string) (User, error) {
	var out User
	err := s.tx(ctx, func(r repos) error {
		if _, err := r.userSites.DeleteWhere(ctx, ablage.Eq("user_id", userID)); err != nil {
			return err
		}
		if err := r.users.Patch(ctx, userID, ablage.Row{"sites_only": sites != nil}); err != nil {
			return missing(err, errUserNotFound)
		}
		if err := addUserSites(ctx, r, userID, sites); err != nil {
			return err
		}
		row, err := r.users.Get(ctx, userID)
		if err != nil {
			return err
		}
		out = userOf(row)
		return nil
	})
	return out, err
}

func addUserSites(ctx context.Context, r repos, userID string, sites []string) error {
	for _, id := range sites {
		if err := r.userSites.Create(ctx, &userSiteRow{UserID: userID, SiteID: id}); err != nil {
			if errors.Is(err, ablage.ErrReference) {
				return errSiteNotFound
			}
			if errors.Is(err, ablage.ErrDuplicate) {
				continue
			}
			return err
		}
	}
	return nil
}
