package backup

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/owncms/internal/backup/repo"
	"github.com/ownlabs-dev/owncms/internal/store"
)

// Restoring a whole instance (`owncms restore`): a snapshot on a backup
// target back into an empty data directory, and into an empty Postgres
// database when the data is to be kept there. Everything read from the
// target is untrusted: paths stay below their part, no links, and nothing
// is written over anything that exists.

// ErrInTheWay means data exists where a restore would write.
var ErrInTheWay = errors.New("restore: data exists where the backup would go")

// dbJournals are the files SQLite keeps next to a database.
var dbJournals = []string{"-wal", "-shm", "-journal"}

// restoreWork is the folder in the data directory a restore works in
// (a database file to load into Postgres); removed at its end.
const restoreWork = "tmp-restore"

// RestoreOptions are the choices of RestoreDataDir.
type RestoreOptions struct {
	// Database is the Postgres database to restore the data into
	// (postgres://…); "" keeps it in SQLite in the data directory.
	Database string
	// Prepare, if set, is called with the opened database and the restored
	// secret key before the data is loaded into it: internal/control sets
	// up the tables of the sign-in there.
	Prepare func(ctx context.Context, st *store.Store, box *panzerschrank.Box) error
	// Progress, if set, is called after every file.
	Progress func(repo.RestoreProgress)
}

// RestoreReport tells what RestoreDataDir did.
type RestoreReport struct {
	// Snapshot is the id of the restored snapshot ("latest" resolved).
	Snapshot string
	// Database says how the database came back: "sqlite" (the file),
	// "loaded into sqlite" or "loaded into postgres" (from a dump or a
	// copy of the file); Rows how many rows were loaded then.
	Database string
	Rows     int64
	// Skipped are parts of the snapshot this OwnCMS does not know.
	Skipped []string
	repo.RestoreSummary
}

// ResolveSnapshot returns id, or the id of the newest snapshot for
// "latest".
func ResolveSnapshot(ctx context.Context, r *repo.Repo, id string) (string, error) {
	if id != "latest" {
		return id, nil
	}
	snaps, err := r.Snapshots(ctx)
	if err != nil {
		return "", err
	}
	if len(snaps) == 0 {
		return "", errors.New("restore: the target holds no backups")
	}
	return snaps[0].ID, nil
}

// RestoreDataDir restores the snapshot snapshotID ("latest": the newest)
// into dataDir, which is created (0700) if it does not exist: the secret
// key, the media and the database (the SQLite file, or loaded into the
// database o.Database names; a dump of a Postgres database is loaded into
// SQLite when none is named). It first checks the whole snapshot and that
// nothing is in the way: secret.key, owncms.db and its journals, a media
// folder that is not empty, and with o.Database a database that holds
// data (ErrInTheWay). OwnCMS must not run on dataDir.
func RestoreDataDir(ctx context.Context, r *repo.Repo, snapshotID, dataDir string, o RestoreOptions) (RestoreReport, error) {
	var rep RestoreReport
	id, err := ResolveSnapshot(ctx, r, snapshotID)
	if err != nil {
		return rep, err
	}
	s, err := r.Snapshot(ctx, id)
	if err != nil {
		return rep, err
	}
	rep.Snapshot = s.ID
	for i, p := range s.Parts {
		if slices.Contains(s.Parts[:i], p) {
			return rep, fmt.Errorf("restore: the backup names the part %q twice", p)
		}
		if p != DBFile && p != DumpFile && p != SecretKeyFile && p != MediaDir {
			rep.Skipped = append(rep.Skipped, p)
		}
	}
	hasFile, hasDump := slices.Contains(s.Parts, DBFile), slices.Contains(s.Parts, DumpFile)
	switch {
	case hasFile == hasDump:
		return rep, errors.New("restore: the backup holds no database of OwnCMS (owncms.db or owncms-db.jsonl), so it cannot restore an instance")
	case !slices.Contains(s.Parts, SecretKeyFile):
		return rep, errors.New("restore: the backup holds no secret.key")
	}
	if err := checkSnapshot(ctx, s); err != nil {
		return rep, err
	}

	// Check everything before changing anything.
	if fi, err := os.Lstat(dataDir); err == nil && !fi.IsDir() {
		return rep, fmt.Errorf("restore: %s is not a directory", dataDir)
	}
	var inTheWay []string
	check := []string{SecretKeyFile, restoreWork}
	if o.Database == "" {
		check = append(check, DBFile)
		for _, j := range dbJournals {
			check = append(check, DBFile+j)
		}
	}
	for _, p := range check {
		full := filepath.Join(dataDir, p)
		if _, err := os.Lstat(full); err == nil {
			inTheWay = append(inTheWay, full)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return rep, err
		}
	}
	media := filepath.Join(dataDir, MediaDir)
	emptyMedia := false
	if fi, err := os.Lstat(media); err == nil {
		entries, rerr := os.ReadDir(media)
		if !fi.IsDir() || rerr != nil || len(entries) > 0 {
			inTheWay = append(inTheWay, media)
		} else {
			emptyMedia = true
		}
	}
	if len(inTheWay) > 0 {
		return rep, fmt.Errorf("%w: %s (restore into an empty data directory)", ErrInTheWay, strings.Join(inTheWay, ", "))
	}
	var target *store.Store
	if o.Database != "" {
		if target, err = store.OpenPostgres(o.Database); err != nil {
			return rep, err
		}
		defer target.Close()
		if err := target.CheckEmpty(ctx); err != nil {
			return rep, fmt.Errorf("%w: the database %w (restore into an empty database)", ErrInTheWay, err)
		}
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return rep, err
	}
	if emptyMedia {
		if err := os.Remove(media); err != nil {
			return rep, err
		}
	}
	root, err := os.OpenRoot(dataDir)
	if err != nil {
		return rep, err
	}
	defer root.Close()

	// The key and the media, then the database.
	sum, err := r.RestoreFiles(ctx, s.ID, root, repo.RestoreOptions{Filter: repo.Under(SecretKeyFile, MediaDir), Progress: o.Progress})
	rep.RestoreSummary = sum
	if err != nil {
		return rep, err
	}
	if !slices.Contains(s.Parts, MediaDir) {
		if err := root.Mkdir(MediaDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return rep, err
		}
	}
	box, err := panzerschrank.OpenKeyFile(filepath.Join(dataDir, SecretKeyFile))
	if err != nil {
		return rep, fmt.Errorf("restore: the secret key of the backup: %w", err)
	}
	add := func(s repo.RestoreSummary) {
		rep.Files += s.Files
		rep.Dirs += s.Dirs
		rep.Links += s.Links
		rep.Bytes += s.Bytes
	}
	switch {
	case hasFile && o.Database == "":
		rep.Database = "sqlite"
		sum, err := r.RestoreFiles(ctx, s.ID, root, repo.RestoreOptions{Filter: repo.Under(DBFile), Progress: o.Progress})
		add(sum)
		if err != nil {
			return rep, err
		}
		return rep, os.Chmod(filepath.Join(dataDir, DBFile), 0o600)
	case hasFile:
		// The SQLite file of the backup, copied into Postgres.
		rep.Database = "loaded into postgres"
		if err := root.Mkdir(restoreWork, 0o700); err != nil {
			return rep, err
		}
		defer os.RemoveAll(filepath.Join(dataDir, restoreWork))
		work, err := root.OpenRoot(restoreWork)
		if err != nil {
			return rep, err
		}
		defer work.Close()
		sum, err := r.RestoreFiles(ctx, s.ID, work, repo.RestoreOptions{Filter: repo.Under(DBFile), Progress: o.Progress})
		add(sum)
		if err != nil {
			return rep, err
		}
		src, err := store.OpenSQLite(filepath.Join(dataDir, restoreWork, DBFile))
		if err != nil {
			return rep, fmt.Errorf("restore: the database of the backup: %w", err)
		}
		defer src.Close()
		if o.Prepare != nil {
			if err := o.Prepare(ctx, src, box); err != nil {
				return rep, err
			}
			if err := o.Prepare(ctx, target, box); err != nil {
				return rep, err
			}
		}
		rep.Rows, err = copyDB(ctx, src, target)
		return rep, err
	default:
		// A dump, loaded into Postgres or a new SQLite database.
		rep.Database = "loaded into postgres"
		if target == nil {
			rep.Database = "loaded into sqlite"
			if target, err = store.OpenSQLite(filepath.Join(dataDir, DBFile)); err != nil {
				return rep, err
			}
			defer target.Close()
		}
		if o.Prepare != nil {
			if err := o.Prepare(ctx, target, box); err != nil {
				return rep, err
			}
		}
		pr, pw := io.Pipe()
		done := make(chan error, 1)
		go func() {
			sum, err := r.RestoreTar(ctx, s.ID, pw, repo.RestoreOptions{Filter: repo.Under(DumpFile)})
			add(sum)
			pw.CloseWithError(err)
			done <- err
		}()
		rows, lerr := loadTar(ctx, pr, target)
		if lerr == nil {
			_, lerr = io.Copy(io.Discard, pr) // the end of the stream
		}
		pr.CloseWithError(errors.New("the restore stopped reading"))
		terr := <-done
		rep.Rows = rows
		if lerr != nil {
			return rep, lerr
		}
		return rep, terr
	}
}

// loadTar loads the dump that is the one file of the tar stream r.
func loadTar(ctx context.Context, r io.Reader, st *store.Store) (int64, error) {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err != nil {
			return 0, fmt.Errorf("restore: the database dump: %w", err)
		}
		if hdr.Name == DumpFile && hdr.Typeflag == tar.TypeReg {
			n, err := st.Load(ctx, tr)
			if err != nil {
				return n, fmt.Errorf("restore: %w", err)
			}
			_, err = io.Copy(io.Discard, tr)
			return n, err
		}
	}
}

// copyDB copies every row of src into the empty database dst.
func copyDB(ctx context.Context, src, dst *store.Store) (int64, error) {
	pr, pw := io.Pipe()
	go func() {
		_, err := src.Dump(ctx, pw)
		pw.CloseWithError(err)
	}()
	n, err := dst.Load(ctx, pr)
	pr.CloseWithError(errors.New("the restore stopped reading"))
	return n, err
}

// checkSnapshot checks the entries of the snapshot: the parts that are
// files are files, the media part is a folder of folders and files.
func checkSnapshot(ctx context.Context, s *repo.Snapshot) error {
	for e, err := range s.Entries(ctx) {
		if err != nil {
			return err
		}
		part, rest, _ := strings.Cut(e.Path, "/")
		switch part {
		case DBFile, DumpFile, SecretKeyFile:
			if rest != "" || !e.Mode.IsRegular() {
				return fmt.Errorf("restore: %s in the backup is not a file", part)
			}
		case MediaDir:
			if rest == "" && !e.Mode.IsDir() {
				return fmt.Errorf("restore: %s in the backup is not a folder", part)
			}
			if !e.Mode.IsDir() && !e.Mode.IsRegular() {
				return fmt.Errorf("restore: the backup holds %q, which is neither a file nor a folder", e.Path)
			}
		}
	}
	return nil
}
