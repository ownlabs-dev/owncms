package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ownlabs-dev/depot/local"

	"github.com/ownlabs-dev/owncms/internal/store"
)

// Layout of the data directory.
const (
	dbFile = "owncms.db" // the SQLite database, unless -database names Postgres
	// lockFile is held (flock) by owncms serve, so two never use one data
	// directory. The lock goes with the process: a crash leaves no stale
	// lock.
	lockFile = "owncms.lock"
)

// prepareDataDir creates the data directory. It holds the secret key, so
// it is made 0700 when OwnCMS's user owns it. It may be a volume someone
// else created (a container platform mounting it as root, with OwnCMS's
// user allowed to write): then a warning says so.
func prepareDataDir(data string) error {
	if err := os.MkdirAll(data, 0o700); err != nil {
		return err
	}
	fi, err := os.Stat(data)
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) == os.Getuid() {
		if fi.Mode().Perm() != 0o700 {
			return os.Chmod(data, 0o700)
		}
		return nil
	}
	if fi.Mode().Perm()&0o077 != 0 {
		slog.Warn("the data directory belongs to another user and others may enter it; OwnCMS keeps its own files in it private, but consider making it owned by the user OwnCMS runs as with mode 0700",
			"dir", data, "mode", fs.FileMode(fi.Mode().Perm()).String())
	}
	return nil
}

// errDataDirInUse: another process holds the data directory's lock.
var errDataDirInUse = errors.New("another OwnCMS process uses this data directory")

// lockDataDir takes the lock of the data directory, which must exist. The
// file stays open (and locked) until the process ends or it is closed.
func lockDataDir(data string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(data, lockFile), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errDataDirInUse
		}
		return nil, fmt.Errorf("lock %s: %w", data, err)
	}
	return f, nil
}

// openStore opens the database: Postgres when database is a postgres://
// or postgresql:// URL, else SQLite in the data directory.
func openStore(data, database string) (*store.Store, error) {
	switch {
	case database == "":
		return store.OpenSQLite(filepath.Join(data, dbFile))
	case strings.HasPrefix(database, "postgres://"), strings.HasPrefix(database, "postgresql://"):
		return store.OpenPostgres(database)
	}
	return nil, errors.New("-database must be empty (SQLite in the data directory) or a postgres:// URL")
}

// mediaDirs prepares the directories for media in the data directory:
// media/ holds their content, tmp/ uploads while they are checked (emptied
// here, at the start).
func mediaDirs(data string) (*local.Store, string, error) {
	dir := filepath.Join(data, "media")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "", err
	}
	media, err := local.New(dir)
	if err != nil {
		return nil, "", fmt.Errorf("media: %w", err)
	}
	tmp := filepath.Join(data, "tmp")
	if err := os.RemoveAll(tmp); err != nil {
		return nil, "", err
	}
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return nil, "", err
	}
	return media, tmp, nil
}
