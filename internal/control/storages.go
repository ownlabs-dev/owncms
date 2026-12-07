package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/ownlabs-dev/depot"

	"github.com/ownlabs-dev/owncms/internal/store"
)

// Storages are where the content of media is kept: the data directory
// (always there, LocalStorageID) and storages admins of all sites add (S3
// or S3-compatible object storage, SFTP). New media go to the current
// storage; each medium remembers its own, so choosing another one never
// moves anything, and a storage that holds media cannot be removed. Keys
// and passwords are sealed with the secret key and never shown again.
// Only a person signed in with a password manages storages, never an
// access token: they hold credentials of other systems.

// storageOpenTimeout bounds connecting to a storage.
const storageOpenTimeout = 30 * time.Second

// Storage is what callers see of a storage. Secrets says which secrets
// are set, never what they are. Media counts the media kept in it.
type Storage struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Settings  StorageSettings `json:"settings"`
	Secrets   []string        `json:"secrets_set"`
	Current   bool            `json:"current"`
	Media     int64           `json:"media"`
	Version   int64           `json:"version"`
	CreatedAt *time.Time      `json:"created_at,omitempty"`
	CreatedBy string          `json:"created_by,omitempty"`
	UpdatedAt *time.Time      `json:"updated_at,omitempty"`
}

// NewStorage is a storage to add. Use makes it the current one.
type NewStorage struct {
	Name     string
	Settings StorageSettings
	Secrets  StorageSecrets
	Use      bool
}

// StorageChange changes a storage; nil stays. Empty secrets keep theirs.
// Version is the version the change was made on (0: whatever is current).
type StorageChange struct {
	Version  int64
	Name     *string
	Settings *StorageSettings
	Secrets  StorageSecrets
}

var errStorageNotFound = errorf(NotFound, "storage not found")

// storagePurpose binds a sealed secret to its storage.
func storagePurpose(id string) string { return "owncms:storage:" + id }

func needStorageAdmin(a Actor) error {
	if err := needSession(a, "managing where images and files are kept"); err != nil {
		return err
	}
	return needInstanceAdmin(a)
}

// storeCache keeps the opened storages, by id and version.
type storeCache struct {
	mu   sync.Mutex
	open map[string]cachedStore
}

type cachedStore struct {
	version int64
	st      openedStore
}

// close ends every connection (at shutdown).
func (c *storeCache) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, cs := range c.open {
		cs.st.Close()
		delete(c.open, id)
	}
}

// drop forgets an opened storage after it changed or was removed.
func (c *storeCache) drop(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cs, ok := c.open[id]; ok {
		cs.st.Close()
		delete(c.open, id)
	}
}

func (s *Service) storageView(ctx context.Context, st store.Storage) (Storage, error) {
	var set StorageSettings
	if err := json.Unmarshal([]byte(st.Settings), &set); err != nil {
		return Storage{}, newError(Internal, fmt.Errorf("settings of storage %s: %w", st.ID, err))
	}
	n, err := s.store.MediaInStorage(ctx, st.ID)
	if err != nil {
		return Storage{}, storeError(err)
	}
	v := Storage{ID: st.ID, Name: st.Name, Settings: set, Secrets: []string{}, Current: st.Current, Media: n, Version: st.Version,
		CreatedAt: &st.CreatedAt, CreatedBy: st.CreatedBy, UpdatedAt: &st.UpdatedAt}
	if sec, err := s.storageSecrets(st); err == nil {
		for name, val := range map[string]string{"secret_access_key": sec.SecretAccessKey, "password": sec.Password,
			"private_key": sec.PrivateKey, "private_key_passphrase": sec.PrivateKeyPassphrase} {
			if val != "" {
				v.Secrets = append(v.Secrets, name)
			}
		}
		slices.Sort(v.Secrets)
	}
	return v, nil
}

func (s *Service) storageSecrets(st store.Storage) (StorageSecrets, error) {
	var sec StorageSecrets
	if st.Secret == "" {
		return sec, nil
	}
	if s.secrets == nil {
		return sec, errorf(Unavailable, "the secret key is not available")
	}
	plain, err := s.secrets.OpenString(st.Secret, storagePurpose(st.ID))
	if err != nil {
		slog.Error("could not open the keys of a storage; was secret.key replaced?", "storage", st.ID, "err", err)
		return sec, errorf(Unavailable, "the keys of the storage %q cannot be read; the reason is in the server's log", st.Name)
	}
	if err := json.Unmarshal([]byte(plain), &sec); err != nil {
		return sec, newError(Internal, err)
	}
	return sec, nil
}

func (s *Service) sealSecrets(id string, sec StorageSecrets) (string, error) {
	if s.secrets == nil {
		return "", errorf(Unavailable, "storages need the secret key (secret.key in the data directory)")
	}
	b, err := json.Marshal(sec)
	if err != nil {
		return "", newError(Internal, err)
	}
	return s.secrets.SealString(string(b), storagePurpose(id)), nil
}

// localStorage describes the data directory.
func (s *Service) localStorage(ctx context.Context, current bool) (Storage, error) {
	n, err := s.store.MediaInStorage(ctx, "")
	if err != nil {
		return Storage{}, storeError(err)
	}
	return Storage{ID: LocalStorageID, Name: "Data directory", Settings: StorageSettings{Kind: StorageLocal}, Secrets: []string{},
		Current: current, Media: n}, nil
}

// Storages lists the storages: the data directory first.
func (s *Service) Storages(ctx context.Context, a Actor) ([]Storage, error) {
	if err := needStorageAdmin(a); err != nil {
		return nil, err
	}
	list, err := s.store.Storages(ctx)
	if err != nil {
		return nil, storeError(err)
	}
	current := false
	out := make([]Storage, 0, len(list)+1)
	for _, st := range list {
		v, err := s.storageView(ctx, st)
		if err != nil {
			return nil, err
		}
		current = current || v.Current
		out = append(out, v)
	}
	local, err := s.localStorage(ctx, !current)
	if err != nil {
		return nil, err
	}
	return append([]Storage{local}, out...), nil
}

// checkStorage opens a storage with the settings and checks that it
// works, then closes it again.
func (s *Service) checkStorage(ctx context.Context, set StorageSettings, sec StorageSecrets) error {
	ctx, cancel := context.WithTimeout(ctx, storageOpenTimeout)
	defer cancel()
	st, err := s.openStorage(ctx, set, sec)
	if err != nil {
		return errorf(Invalid, "the storage could not be reached: %v", err)
	}
	defer st.Close()
	if err := probeStorage(ctx, st); err != nil {
		return errorf(Invalid, "the storage does not work: %v", err)
	}
	return nil
}

// CreateStorage adds a storage after checking that it works.
func (s *Service) CreateStorage(ctx context.Context, a Actor, n NewStorage) (Storage, error) {
	if err := needStorageAdmin(a); err != nil {
		return Storage{}, err
	}
	name, err := shortName(n.Name, "storage")
	if err != nil {
		return Storage{}, err
	}
	set := n.Settings.clean()
	if err := set.validate(n.Secrets); err != nil {
		return Storage{}, err
	}
	if err := s.checkStorage(ctx, set, n.Secrets); err != nil {
		return Storage{}, err
	}
	id := store.NewID()
	sealed, err := s.sealSecrets(id, n.Secrets)
	if err != nil {
		return Storage{}, err
	}
	raw, _ := json.Marshal(set)
	st, err := s.store.CreateStorage(ctx, store.Storage{ID: id, Name: name, Kind: set.Kind, Settings: string(raw), Secret: sealed, CreatedBy: a.label()})
	if err != nil {
		return Storage{}, storeError(err)
	}
	s.recordAbout(ctx, a, "storage.create", store.TargetStorage, st.ID, name, set.describe())
	if n.Use {
		if err := s.UseStorage(ctx, a, id); err != nil {
			return Storage{}, err
		}
		if st, err = s.store.Storage(ctx, id); err != nil {
			return Storage{}, storeError(err)
		}
	}
	return s.storageView(ctx, st)
}

// describe names a storage's place without secrets, for the activity log.
func (c StorageSettings) describe() string {
	switch c.Kind {
	case StorageS3:
		where := c.Bucket
		if c.Prefix != "" {
			where += "/" + c.Prefix
		}
		endpoint := c.Endpoint
		if endpoint == "" {
			endpoint = "Amazon S3 " + c.Region
		}
		return fmt.Sprintf("S3 bucket %s at %s", where, endpoint)
	case StorageSFTP:
		root := c.Root
		if root == "" {
			root = "the home folder"
		}
		return fmt.Sprintf("SFTP %s@%s in %s", c.User, c.Addr, root)
	}
	return "the data directory"
}

// UpdateStorage changes a storage after checking that it still works.
// Media already in it must still be there: change the place only to the
// same data elsewhere.
func (s *Service) UpdateStorage(ctx context.Context, a Actor, id string, c StorageChange) (Storage, error) {
	if err := needStorageAdmin(a); err != nil {
		return Storage{}, err
	}
	if id == LocalStorageID {
		return Storage{}, errorf(Invalid, "the data directory has no settings")
	}
	cur, err := s.store.Storage(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return Storage{}, errStorageNotFound
	}
	if err != nil {
		return Storage{}, storeError(err)
	}
	view, err := s.storageView(ctx, cur)
	if err != nil {
		return Storage{}, err
	}
	old, err := s.storageSecrets(cur)
	if err != nil {
		return Storage{}, err
	}
	next := cur
	if c.Version != 0 {
		next.Version = c.Version
	}
	if c.Name != nil {
		if next.Name, err = shortName(*c.Name, "storage"); err != nil {
			return Storage{}, err
		}
	}
	set := view.Settings
	if c.Settings != nil {
		set = c.Settings.clean()
		if set.Kind != view.Settings.Kind {
			return Storage{}, errorf(Invalid, "the kind of a storage cannot change; add another storage instead")
		}
	}
	sec := c.Secrets.merge(old)
	if err := set.validate(sec); err != nil {
		return Storage{}, err
	}
	if c.Settings != nil || c.Secrets != (StorageSecrets{}) {
		if err := s.checkStorage(ctx, set, sec); err != nil {
			return Storage{}, err
		}
	}
	if next.Secret, err = s.sealSecrets(id, sec); err != nil {
		return Storage{}, err
	}
	raw, _ := json.Marshal(set)
	next.Settings, next.UpdatedBy = string(raw), a.label()
	saved, err := s.store.UpdateStorage(ctx, next)
	if err != nil {
		return Storage{}, storeError(err)
	}
	s.stores.drop(id)
	s.recordAbout(ctx, a, "storage.update", store.TargetStorage, saved.ID, saved.Name, set.describe())
	return s.storageView(ctx, saved)
}

// UseStorage makes the storage the one new media go to
// (LocalStorageID: the data directory).
func (s *Service) UseStorage(ctx context.Context, a Actor, id string) error {
	if err := needStorageAdmin(a); err != nil {
		return err
	}
	name := "Data directory"
	target := ""
	if id != LocalStorageID {
		st, err := s.store.Storage(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			return errStorageNotFound
		}
		if err != nil {
			return storeError(err)
		}
		name, target = st.Name, st.ID
	}
	if err := s.store.SetCurrentStorage(ctx, target); err != nil {
		return storeError(err)
	}
	s.recordAbout(ctx, a, "storage.use", store.TargetStorage, id, name, "")
	return nil
}

// CheckStorage checks that a storage works now.
func (s *Service) CheckStorage(ctx context.Context, a Actor, id string) error {
	if err := needStorageAdmin(a); err != nil {
		return err
	}
	if id == LocalStorageID {
		if err := probeStorage(ctx, s.media); err != nil {
			return errorf(Invalid, "the data directory does not work: %v", err)
		}
		return nil
	}
	cur, err := s.store.Storage(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return errStorageNotFound
	}
	if err != nil {
		return storeError(err)
	}
	view, err := s.storageView(ctx, cur)
	if err != nil {
		return err
	}
	sec, err := s.storageSecrets(cur)
	if err != nil {
		return err
	}
	return s.checkStorage(ctx, view.Settings, sec)
}

// DeleteStorage removes a storage that holds no media and is not the
// current one.
func (s *Service) DeleteStorage(ctx context.Context, a Actor, id string) error {
	if err := needStorageAdmin(a); err != nil {
		return err
	}
	if id == LocalStorageID {
		return errorf(Invalid, "the data directory cannot be removed")
	}
	cur, err := s.store.Storage(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return errStorageNotFound
	}
	if err != nil {
		return storeError(err)
	}
	if err := s.store.DeleteStorage(ctx, id); err != nil {
		return storeError(err)
	}
	s.stores.drop(id)
	s.record(ctx, a, "storage.delete", cur.Name, "")
	return nil
}

// mediaStore returns the storage with the id ("" the data directory),
// opened once and kept open.
func (s *Service) mediaStore(ctx context.Context, id string) (depot.Store, error) {
	if id == "" {
		if s.media == nil {
			return nil, errorf(Unavailable, "there is no storage for media")
		}
		return s.media, nil
	}
	st, err := s.store.Storage(ctx, id)
	if err != nil {
		return nil, storeError(err)
	}
	s.stores.mu.Lock()
	defer s.stores.mu.Unlock()
	if cs, ok := s.stores.open[id]; ok && cs.version == st.Version {
		return cs.st, nil
	} else if ok {
		cs.st.Close()
		delete(s.stores.open, id)
	}
	view, err := s.storageView(ctx, st)
	if err != nil {
		return nil, err
	}
	sec, err := s.storageSecrets(st)
	if err != nil {
		return nil, err
	}
	octx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storageOpenTimeout)
	defer cancel()
	opened, err := s.openStorage(octx, view.Settings, sec)
	if err != nil {
		slog.Warn("could not open a storage", "storage", st.Name, "err", err)
		return nil, errorf(Unavailable, "the storage %q cannot be reached right now", st.Name)
	}
	s.stores.open[id] = cachedStore{version: st.Version, st: opened}
	return opened, nil
}

// uploadStore returns the storage new media go to and its id ("" the data
// directory).
func (s *Service) uploadStore(ctx context.Context) (string, depot.Store, error) {
	st, ok, err := s.store.CurrentStorage(ctx)
	if err != nil {
		return "", nil, storeError(err)
	}
	if !ok {
		d, err := s.mediaStore(ctx, "")
		return "", d, err
	}
	d, err := s.mediaStore(ctx, st.ID)
	return st.ID, d, err
}

// allStores returns every storage that can be opened, for removing the
// media of a deleted site from all of them.
func (s *Service) allStores(ctx context.Context) []depot.Store {
	var out []depot.Store
	if s.media != nil {
		out = append(out, s.media)
	}
	list, err := s.store.Storages(ctx)
	if err != nil {
		slog.Warn("could not list the storages", "err", err)
		return out
	}
	for _, st := range list {
		if d, err := s.mediaStore(ctx, st.ID); err == nil {
			out = append(out, d)
		}
	}
	return out
}
