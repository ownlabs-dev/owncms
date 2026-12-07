// Package backup makes the parts of a backup of an OwnCMS data directory
// and restores them, on top of the encrypted, incremental backup format of
// repo (copied from OwnMail) and the places of internal/target. A backup
// holds the database, the key that opens the secrets sealed in it and the
// media in the data directory: it must be kept as safe as the server.
//
// The parts of a snapshot are part of the stored format and frozen once
// released (see the knowledge bundle, concepts/backup-format.md); a
// change needs a design review:
//
//	owncms.db        the SQLite database, a consistent copy (VACUUM INTO)
//	owncms-db.jsonl  instead of owncms.db when the data is in Postgres:
//	                 a dump of every table from one snapshot (store.Dump)
//	secret.key       the panzerschrank key of the data directory
//	media/           the media kept in the data directory (depot's blob
//	                 names below it), without the variants of images,
//	                 which are made again when asked for
//
// Media kept on S3 or SFTP storages are not in a backup: they stay where
// they are, and a restored OwnCMS reaches them again with the keys sealed
// in the database (secret.key is in the backup).
package backup

import (
	"archive/tar"
	"context"
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ownlabs-dev/depot"
	"github.com/ownlabs-dev/panzerschrank"
	_ "modernc.org/sqlite" // VACUUM INTO

	"github.com/ownlabs-dev/owncms/internal/backup/repo"
	"github.com/ownlabs-dev/owncms/internal/store"
)

// Names of the parts in the data directory and in a snapshot.
const (
	// DBFile is the SQLite database in the data directory.
	DBFile = "owncms.db"
	// DumpFile is the dump of a Postgres database in a snapshot.
	DumpFile = "owncms-db.jsonl"
	// SecretKeyFile is the key that opens the sealed values in the
	// database.
	SecretKeyFile = panzerschrank.KeyFile
	// MediaDir holds the content of the media kept in the data directory.
	MediaDir = "media"
)

// sqliteHeader starts every SQLite database file.
const sqliteHeader = "SQLite format 3\x00"

// Parts returns the parts of a backup of the data directory dataDir whose
// database is st: the database (a copy of the SQLite file, or a dump of
// any other), the secret key and the media. They read the data directory
// and the database only when repo.Repo.Backup runs them, so ctx must last
// until then.
func Parts(ctx context.Context, dataDir string, st *store.Store) []repo.Part {
	db := repo.Part{Name: DumpFile, File: func(w io.Writer) error {
		_, err := st.Dump(ctx, w)
		return err
	}}
	if file := st.File(); file != "" {
		db = repo.Part{Name: DBFile, File: func(w io.Writer) error { return WriteDB(w, file) }}
	}
	mediaDir := filepath.Join(dataDir, MediaDir)
	return []repo.Part{
		db,
		{Name: SecretKeyFile, File: func(w io.Writer) error { return WriteKey(w, dataDir) }},
		{Name: MediaDir, Tar: func(w io.Writer) error { return WriteMedia(w, mediaDir) }},
	}
}

// VacuumInto writes a consistent copy of the SQLite database at file to
// dest (which must not exist), mode 0600. It is safe while the database is
// in use.
func VacuumInto(file, dest string) error {
	if _, err := os.Stat(file); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", file+"?_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.Exec(`VACUUM INTO ?`, dest); err != nil {
		return err
	}
	return os.Chmod(dest, 0o600)
}

// WriteDB writes a consistent copy of the SQLite database file to w.
func WriteDB(w io.Writer, file string) error {
	tmp, err := os.MkdirTemp("", "owncms-db-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dbCopy := filepath.Join(tmp, DBFile)
	if err := VacuumInto(file, dbCopy); err != nil {
		return err
	}
	f, err := os.Open(dbCopy)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, len(sqliteHeader))
	if _, err := io.ReadFull(f, head); err != nil || string(head) != sqliteHeader {
		return errors.New("the copy is not an SQLite database")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

// WriteKey copies the secret key in dataDir to w.
func WriteKey(w io.Writer, dataDir string) error {
	f, err := os.Open(filepath.Join(dataDir, SecretKeyFile))
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, io.LimitReader(f, 64<<10))
	return err
}

// variantName matches the name of a variant of an image next to its
// original (<blob>-w640.webp, <blob>-full.avif; see internal/control,
// variants.go). The names of originals hold no dot.
var variantName = regexp.MustCompile(`-(w[0-9]+|full)\.(webp|avif|jpg|png)$`)

// leftOut tells whether a file of the media folder stays out of backups:
// variants of images, which are made again when asked for, and depot's
// temporary files of uploads under way.
func leftOut(name string) bool {
	return strings.HasPrefix(name, depot.ReservedPrefix) || variantName.MatchString(name)
}

// WriteMedia writes the media folder root to w as an uncompressed tar
// stream with every entry under MediaDir, in tree order, leaving out what
// leftOut names. Every file carries its change time and inode
// (repo.IdentityRecords) for the backup cache. Files are opened without
// following links and copied up to the size they had when opened. A file
// that cannot be read, disappears or changes while it is read, a link and
// a special file are reported in the stream (repo.PAXSkipped) instead of
// failing it; a missing root gives an empty stream, an unreadable one
// fails.
func WriteMedia(w io.Writer, root string) error {
	tw := tar.NewWriter(w)
	if _, err := os.Lstat(root); errors.Is(err, fs.ErrNotExist) {
		return tw.Close()
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		name := filepath.ToSlash(filepath.Join(MediaDir, rel))
		if err != nil {
			if path == root {
				return err
			}
			return writeSkipped(tw, name, skipReason(err))
		}
		if path != root && leftOut(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			if path == root {
				return err
			}
			return writeSkipped(tw, name, skipReason(err))
		}
		switch {
		case fi.Mode().IsRegular():
			return writeRegular(tw, path, name, true, func(fi fs.FileInfo) (*tar.Header, error) {
				hdr, err := entryHeader(name, fi)
				if err == nil {
					hdr.PAXRecords = repo.IdentityRecords(fi)
				}
				return hdr, err
			})
		case fi.IsDir():
			hdr, err := entryHeader(name, fi)
			if err != nil {
				return err
			}
			hdr.Name += "/"
			return tw.WriteHeader(hdr)
		case fi.Mode()&fs.ModeSymlink != 0:
			// depot never makes links; one there is not OwnCMS's.
			return writeSkipped(tw, name, skipLink)
		}
		return writeSkipped(tw, name, skipSpecial)
	})
	if err != nil {
		return err
	}
	return tw.Close()
}

// skipLink: links in the media folder are not followed or kept.
const skipLink = "it is a link"

func entryHeader(name string, fi fs.FileInfo) (*tar.Header, error) {
	hdr, err := tar.FileInfoHeader(fi, "")
	if err != nil {
		return nil, err
	}
	hdr.Name = name
	// No owner names: a restore gives everything to the user running it.
	// Keep the times exact, and drop what FileInfoHeader takes from the
	// system that the backup does not use.
	hdr.Uname, hdr.Gname = "", ""
	hdr.Format = tar.FormatPAX
	hdr.AccessTime, hdr.ChangeTime = time.Time{}, time.Time{}
	return hdr, nil
}
