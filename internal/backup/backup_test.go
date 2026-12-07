package backup

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/ownlabs-dev/depot/local"
	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/owncms/internal/backup/repo"
	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

// streamEntry is one header of a stream: its name, what it holds and,
// for a report, why the entry was left out.
type streamEntry struct {
	name, body, skipped string
	typ                 byte
}

func readStream(t *testing.T, data []byte) []streamEntry {
	t.Helper()
	var out []streamEntry
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		out = append(out, streamEntry{name: hdr.Name, body: string(b), skipped: hdr.PAXRecords[repo.PAXSkipped], typ: hdr.Typeflag})
	}
}

func newRepo(t *testing.T) *repo.Repo {
	t.Helper()
	st, err := local.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	r, err := repo.Init(context.Background(), st, repo.NewRecoveryKey(), repo.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func write(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readBody(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The media folder without variants of images and depot's temporary
// files; links and special files are reported, not followed.
func TestWriteMedia(t *testing.T) {
	root := filepath.Join(t.TempDir(), "media")
	blob := filepath.Join(root, "sites", "01site", "ab-c_d")
	write(t, blob, "original")
	for _, v := range []string{"-w640.webp", "-w2560.avif", "-full.jpg", "-full.png"} {
		write(t, blob+v, "variant")
	}
	write(t, filepath.Join(root, "sites", "01site", ".depot-tmp-1234"), "upload")
	os.Symlink(blob, filepath.Join(root, "sites", "01site", "link"))
	if err := syscall.Mkfifo(filepath.Join(root, "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteMedia(&buf, root); err != nil {
		t.Fatal(err)
	}
	var names []string
	reports := map[string]string{}
	for _, e := range readStream(t, buf.Bytes()) {
		if e.skipped != "" {
			reports[e.name] = e.skipped
			continue
		}
		names = append(names, e.name)
		if e.name == "media/sites/01site/ab-c_d" && e.body != "original" {
			t.Errorf("body %q", e.body)
		}
	}
	if got := strings.Join(names, " "); got != "media/ media/sites/ media/sites/01site/ media/sites/01site/ab-c_d" {
		t.Errorf("entries %s", got)
	}
	if len(reports) != 2 || reports["media/fifo"] != skipSpecial || reports["media/sites/01site/link"] != skipLink {
		t.Errorf("reports %v", reports)
	}
	// No media folder: an empty part.
	buf.Reset()
	if err := WriteMedia(&buf, filepath.Join(t.TempDir(), "none")); err != nil || len(readStream(t, buf.Bytes())) != 0 {
		t.Fatalf("missing folder: %v", err)
	}
}

// A file is opened without following a link and copied up to the size it
// had when opened; one that shrank is padded and withdrawn.
func TestWriteRegular(t *testing.T) {
	dir := t.TempDir()
	header := func(name string, then func()) func(fs.FileInfo) (*tar.Header, error) {
		return func(fi fs.FileInfo) (*tar.Header, error) {
			then()
			return &tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: fi.Size(), Format: tar.FormatPAX}, nil
		}
	}
	grows := filepath.Join(dir, "grows")
	write(t, grows, "1234")
	shrinks := filepath.Join(dir, "shrinks")
	write(t, shrinks, "12345678")
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := writeRegular(tw, grows, "media/grows", true, header("media/grows", func() {
		f, _ := os.OpenFile(grows, os.O_APPEND|os.O_WRONLY, 0)
		f.WriteString("5678")
		f.Close()
	})); err != nil {
		t.Fatal(err)
	}
	if err := writeRegular(tw, shrinks, "media/shrinks", true, header("media/shrinks", func() { os.Truncate(shrinks, 2) })); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	got := readStream(t, buf.Bytes())
	if len(got) != 3 || got[0].body != "1234" || got[2].name != "media/shrinks" || got[2].skipped != skipChanged {
		t.Fatalf("%+v", got)
	}
}

// dataDir makes a data directory with a SQLite database, a secret key and
// media; it returns the store on it.
func dataDir(t *testing.T) (string, *store.Store) {
	t.Helper()
	data := t.TempDir()
	st, err := store.OpenSQLite(filepath.Join(data, DBFile))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if _, err := st.CreateSite(context.Background(), store.Site{Key: "blog", Name: "Blog", Languages: []string{"en"}, DefaultLanguage: "en"}); err != nil {
		t.Fatal(err)
	}
	if _, err := panzerschrank.OpenKeyFile(filepath.Join(data, SecretKeyFile)); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(data, MediaDir, "sites", "s1", "blob"), "picture")
	write(t, filepath.Join(data, MediaDir, "sites", "s1", "blob-w640.webp"), "variant")
	write(t, filepath.Join(data, "tmp", "upload"), "not backed up")
	return data, st
}

func TestBackupAndRestoreSQLite(t *testing.T) {
	ctx := context.Background()
	data, st := dataDir(t)
	r := newRepo(t)
	sum, err := r.Backup(ctx, Parts(ctx, data, st), repo.BackupOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Parts) != 3 || sum.Parts[0].Name != DBFile {
		t.Fatalf("parts %+v", sum.Parts)
	}
	to := filepath.Join(t.TempDir(), "new")
	rep, err := RestoreDataDir(ctx, r, "latest", to, RestoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Database != "sqlite" || rep.Snapshot != sum.SnapshotID {
		t.Errorf("report %+v", rep)
	}
	if readBody(t, filepath.Join(to, SecretKeyFile)) != readBody(t, filepath.Join(data, SecretKeyFile)) {
		t.Error("the secret key differs")
	}
	if readBody(t, filepath.Join(to, MediaDir, "sites", "s1", "blob")) != "picture" {
		t.Error("the medium differs")
	}
	for _, p := range []string{filepath.Join(MediaDir, "sites", "s1", "blob-w640.webp"), "tmp"} {
		if _, err := os.Stat(filepath.Join(to, p)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s was restored", p)
		}
	}
	got, err := store.OpenSQLite(filepath.Join(to, DBFile))
	if err != nil {
		t.Fatal(err)
	}
	defer got.Close()
	if sites, err := got.Sites(ctx, nil); err != nil || len(sites) != 1 || sites[0].Key != "blog" {
		t.Fatalf("sites %+v %v", sites, err)
	}
	if fi, err := os.Stat(to); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("data directory %v %v", fi, err)
	}

	// Never over data: not again into the same directory.
	_, err = RestoreDataDir(ctx, r, sum.SnapshotID, to, RestoreOptions{})
	if !errors.Is(err, ErrInTheWay) || !strings.Contains(err.Error(), DBFile) || !strings.Contains(err.Error(), SecretKeyFile) {
		t.Fatalf("restore over data: %v", err)
	}
	// An empty media folder (a data directory OwnCMS started on once
	// without data) is fine.
	again := t.TempDir()
	os.Mkdir(filepath.Join(again, MediaDir), 0o700)
	if _, err := RestoreDataDir(ctx, r, sum.SnapshotID, again, RestoreOptions{}); err != nil {
		t.Fatal(err)
	}
}

// A snapshot of a database in Postgres holds a dump, which is loaded into
// the database given, or into a new SQLite database; a SQLite file goes
// into Postgres the same way.
func TestBackupAndRestoreDump(t *testing.T) {
	ctx := context.Background()
	var pg *storetest.Backend
	for _, b := range storetest.Backends() {
		if b.Name == "postgres" {
			pg = &b
		}
	}
	if pg == nil {
		t.Skip("no Postgres (" + storetest.PostgresEnv + ")")
	}
	data, _ := dataDir(t)
	src := pg.Open(t)
	if _, err := src.CreateSite(ctx, store.Site{Key: "pg", Name: "In Postgres", Languages: []string{"en"}, DefaultLanguage: "en"}); err != nil {
		t.Fatal(err)
	}
	r := newRepo(t)
	sum, err := r.Backup(ctx, Parts(ctx, data, src), repo.BackupOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Parts[0].Name != DumpFile {
		t.Fatalf("parts %+v", sum.Parts)
	}
	// Into SQLite.
	to := t.TempDir()
	rep, err := RestoreDataDir(ctx, r, "latest", to, RestoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Database != "loaded into sqlite" || rep.Rows == 0 {
		t.Errorf("report %+v", rep)
	}
	got, err := store.OpenSQLite(filepath.Join(to, DBFile))
	if err != nil {
		t.Fatal(err)
	}
	if sites, err := got.Sites(ctx, nil); err != nil || len(sites) != 1 || sites[0].Key != "pg" {
		t.Fatalf("sites %+v %v", sites, err)
	}
	got.Close()
	if readBody(t, filepath.Join(to, MediaDir, "sites", "s1", "blob")) != "picture" {
		t.Error("the medium differs")
	}
}
