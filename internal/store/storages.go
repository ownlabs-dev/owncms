package store

import (
	"context"
	"errors"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// Storage is a place media are kept besides the data directory. Settings
// is the JSON of what is not secret, Secret the sealed JSON of the rest.
type Storage struct {
	ID        string
	Name      string
	Kind      string
	Settings  string
	Secret    string
	Current   bool
	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy string
	UpdatedBy string
}

var (
	errStorageNotFound = notFoundf("storage not found")
	errStorageChanged  = conflictf("someone else changed the storage in the meantime; load it again and repeat the change")
)

func storageOf(r storageRow) Storage {
	return Storage{ID: r.ID, Name: r.Name, Kind: r.Kind, Settings: r.Settings, Secret: r.Secret, Current: r.Current,
		Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, CreatedBy: r.CreatedBy, UpdatedBy: r.UpdatedBy}
}

// NewID makes an id as the store does, for rows whose id must be known
// before they are stored (a sealed secret names its row).
func NewID() string { return ablage.NewID() }

// CreateStorage stores a new storage with the id st.ID; Current is set
// with SetCurrentStorage.
func (s *Store) CreateStorage(ctx context.Context, st Storage) (Storage, error) {
	now := s.now()
	row := storageRow{ID: st.ID, Name: st.Name, Kind: st.Kind, Settings: st.Settings, Secret: st.Secret,
		CreatedAt: now, UpdatedAt: now, CreatedBy: st.CreatedBy, UpdatedBy: st.CreatedBy}
	if err := s.r.storages.Create(ctx, &row); err != nil {
		return Storage{}, dup(err, conflictf("this storage exists already"))
	}
	return storageOf(row), nil
}

// Storages lists the storages by name.
func (s *Store) Storages(ctx context.Context) ([]Storage, error) {
	rows, err := s.r.storages.Find(ctx, ablage.Query{OrderBy: []ablage.Order{ablage.Asc("name"), ablage.Asc("id")}})
	if err != nil {
		return nil, err
	}
	out := make([]Storage, len(rows))
	for i, r := range rows {
		out[i] = storageOf(r)
	}
	return out, nil
}

// Storage returns a storage by id.
func (s *Store) Storage(ctx context.Context, id string) (Storage, error) {
	if id == "" {
		return Storage{}, errStorageNotFound
	}
	row, err := s.r.storages.Get(ctx, id)
	if err != nil {
		return Storage{}, missing(err, errStorageNotFound)
	}
	return storageOf(row), nil
}

// UpdateStorage changes a storage's name, settings and secret if its
// version is still st.Version.
func (s *Store) UpdateStorage(ctx context.Context, st Storage) (Storage, error) {
	var out storageRow
	err := s.tx(ctx, func(r repos) error {
		cur, err := r.storages.Get(ctx, st.ID)
		if err != nil {
			return missing(err, errStorageNotFound)
		}
		if cur.Version != st.Version {
			return errStorageChanged
		}
		cur.Name, cur.Settings, cur.Secret, cur.UpdatedBy, cur.UpdatedAt = st.Name, st.Settings, st.Secret, st.UpdatedBy, s.now()
		if err := r.storages.Replace(ctx, &cur); err != nil {
			if errors.Is(err, ablage.ErrStale) {
				return errStorageChanged
			}
			return missing(err, errStorageNotFound)
		}
		out = cur
		return nil
	})
	if err != nil {
		return Storage{}, err
	}
	return storageOf(out), nil
}

// SetCurrentStorage makes the storage with the id the one new media go
// to; "" is the data directory.
func (s *Store) SetCurrentStorage(ctx context.Context, id string) error {
	return s.tx(ctx, func(r repos) error {
		if id != "" {
			if _, err := r.storages.Get(ctx, id); err != nil {
				return missing(err, errStorageNotFound)
			}
		}
		rows, err := r.storages.Find(ctx, ablage.Query{Where: ablage.Eq("current", true)})
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.ID != id {
				if err := r.storages.Patch(ctx, row.ID, ablage.Row{"current": false}); err != nil {
					return err
				}
			}
		}
		if id != "" {
			return r.storages.Patch(ctx, id, ablage.Row{"current": true})
		}
		return nil
	})
}

// CurrentStorage returns the storage new media go to; found false means
// the data directory.
func (s *Store) CurrentStorage(ctx context.Context) (Storage, bool, error) {
	row, err := s.r.storages.First(ctx, ablage.Query{Where: ablage.Eq("current", true)})
	if errors.Is(err, ablage.ErrNotFound) {
		return Storage{}, false, nil
	}
	if err != nil {
		return Storage{}, false, err
	}
	return storageOf(row), true, nil
}

// MediaInStorage counts the media whose content is in the storage ("":
// the data directory).
func (s *Store) MediaInStorage(ctx context.Context, id string) (int64, error) {
	return s.r.media.Count(ctx, ablage.Eq("storage", id))
}

// DeleteStorage removes a storage that holds no media and is not the
// current one.
func (s *Store) DeleteStorage(ctx context.Context, id string) error {
	return s.tx(ctx, func(r repos) error {
		row, err := r.storages.Get(ctx, id)
		if err != nil {
			return missing(err, errStorageNotFound)
		}
		if row.Current {
			return conflictf("new images and files go to this storage; choose another one for them first")
		}
		n, err := r.media.Count(ctx, ablage.Eq("storage", id))
		if err != nil {
			return err
		}
		if n > 0 {
			return conflictf("%d images and files are kept in this storage; it can only be removed when it holds none", n)
		}
		_, err = r.storages.DeleteWhere(ctx, ablage.Eq("id", id))
		return err
	})
}
