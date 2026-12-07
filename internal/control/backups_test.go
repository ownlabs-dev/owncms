package control

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/owncms/internal/backup"
	"github.com/ownlabs-dev/owncms/internal/backup/repo"
	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
	"github.com/ownlabs-dev/owncms/internal/target"
)

// backupService is a service whose data directory holds a secret key and
// the media, with the first admin and a site with an image.
func backupService(t *testing.T, st *store.Store) (*Service, Actor, string) {
	t.Helper()
	data := t.TempDir()
	box, err := panzerschrank.OpenKeyFile(filepath.Join(data, panzerschrank.KeyFile))
	if err != nil {
		t.Fatal(err)
	}
	svc, admin := setUp(t, st)
	svc.secrets = box
	svc.backups = newBackups(data)
	os.MkdirAll(filepath.Join(data, backup.MediaDir), 0o700)
	if svc.media, err = openLocal(filepath.Join(data, backup.MediaDir)); err != nil {
		t.Fatal(err)
	}
	blogSetup(t, svc, admin)
	if _, err := svc.UploadMedium(context.Background(), admin, "blog", NewMedium{Name: "a.png", Body: bytes.NewReader(pngBytes(t, 40, 20))}); err != nil {
		t.Fatal(err)
	}
	return svc, admin, data
}

func openLocal(dir string) (target.Store, error) {
	return target.Open(context.Background(), target.Settings{Kind: target.Local, Dir: dir}, target.Secrets{})
}

func TestBackupSettings(t *testing.T) {
	ctx := context.Background()
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		svc, admin, data := backupService(t, st)
		for _, c := range []struct {
			set  target.Settings
			want string
		}{
			{target.Settings{Kind: "ftp"}, "the kind must be"},
			{target.Settings{Kind: target.Local, Dir: "relative"}, "full path"},
			{target.Settings{Kind: target.Local, Dir: filepath.Join(t.TempDir(), "missing")}, "does not exist"},
			{target.Settings{Kind: target.Local, Dir: filepath.Join(data, backup.MediaDir)}, "inside the data directory"},
			{target.Settings{Kind: target.S3, Region: "r", Bucket: "b", AccessKeyID: "a"}, "secret key"},
		} {
			_, err := svc.TestBackupSettings(ctx, admin, c.set, target.Secrets{})
			wantKind(t, err, Invalid)
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("%+v: %v, want %q", c.set, err, c.want)
			}
		}
		res, err := svc.TestBackupSettings(ctx, admin, target.Settings{Kind: target.Local, Dir: t.TempDir()}, target.Secrets{})
		if err != nil || !res.OK || res.State != "empty" {
			t.Fatalf("test %+v %v", res, err)
		}
		// A place that cannot be reached is a result, not an error, and
		// says nothing technical.
		res, err = svc.TestBackupSettings(ctx, admin, target.Settings{Kind: target.S3, Endpoint: "http://127.0.0.1:1", Region: "r", Bucket: "b",
			AccessKeyID: "a"}, target.Secrets{SecretAccessKey: "very-secret"})
		if err != nil || res.OK || res.Error == "" || strings.Contains(res.Error, "very-secret") || strings.Contains(res.Error, "127.0.0.1") {
			t.Fatalf("unreachable %+v %v", res, err)
		}
	})
}

func TestBackupPermissions(t *testing.T) {
	ctx := context.Background()
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		svc, admin, _ := backupService(t, st)
		tok, err := svc.CreateToken(ctx, admin, "Claude", "write", 0)
		if err != nil {
			t.Fatal(err)
		}
		ta, _ := svc.TokenActor(ctx, tok.Secret)
		_, err = svc.BackupStatus(ctx, ta)
		wantKind(t, err, Forbidden)
		_, err = svc.AddBackupTarget(ctx, ta, NewBackupTarget{Name: "x", Settings: target.Settings{Kind: target.Local, Dir: t.TempDir()}})
		wantKind(t, err, Forbidden)
		_, err = svc.RecoveryKey(ctx, ta)
		wantKind(t, err, Forbidden)
		// An admin of some sites only, signed in with a password.
		some := admin
		some.AllSites = false
		_, err = svc.BackupStatus(ctx, some)
		wantKind(t, err, Forbidden)
		_, err = svc.BackupStatus(ctx, Actor{})
		wantKind(t, err, Unauthenticated)
	})
}

func TestBackups(t *testing.T) {
	ctx := context.Background()
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		svc, admin, _ := backupService(t, st)
		dir := t.TempDir()
		added, err := svc.AddBackupTarget(ctx, admin, NewBackupTarget{Name: "Disk", Settings: target.Settings{Kind: target.Local, Dir: dir}})
		if err != nil {
			t.Fatal(err)
		}
		tg := added.Target
		if added.RecoveryKey == "" || tg.Schedule.Times[0] != "03:00" || tg.Retention != defaultRetention || tg.NextRun == nil || tg.Description != "the folder "+dir {
			t.Fatalf("added %+v", added)
		}
		key, err := repo.ParseRecoveryKey(added.RecoveryKey)
		if err != nil {
			t.Fatal(err)
		}
		// The key is shown until it is confirmed, then never again.
		status, err := svc.BackupStatus(ctx, admin)
		if err != nil || !status.RecoveryKeyUnconfirmed || len(status.Targets) != 1 || !status.Scheduled {
			t.Fatalf("status %+v %v", status, err)
		}
		if k, err := svc.RecoveryKey(ctx, admin); err != nil || k != added.RecoveryKey {
			t.Fatalf("key %q %v", k, err)
		}
		if err := svc.ConfirmRecoveryKey(ctx, admin); err != nil {
			t.Fatal(err)
		}
		_, err = svc.RecoveryKey(ctx, admin)
		wantKind(t, err, NotFound)
		// The second place uses the same key and does not show it.
		other, err := svc.AddBackupTarget(ctx, admin, NewBackupTarget{Name: "Second", Settings: target.Settings{Kind: target.Local, Dir: t.TempDir()},
			Schedule: &BackupSchedule{Times: []string{}}, Retention: &BackupRetention{Last: 2}})
		if err != nil || other.RecoveryKey != "" || len(other.Target.Schedule.Times) != 0 || other.Target.NextRun != nil {
			t.Fatalf("second %+v %v", other, err)
		}
		_, err = svc.AddBackupTarget(ctx, admin, NewBackupTarget{Name: "Disk", Settings: target.Settings{Kind: target.Local, Dir: t.TempDir()}})
		wantKind(t, err, Conflict)

		// Back up now: it runs in the loop, one at a time.
		if _, err := svc.RunBackupNow(ctx, admin, tg.ID); err != nil {
			t.Fatal(err)
		}
		_, err = svc.RunBackupNow(ctx, admin, tg.ID)
		wantKind(t, err, Conflict)
		id, trigger, _, ok := svc.nextBackup(ctx)
		if !ok || id != tg.ID || trigger != triggerManual {
			t.Fatalf("next %s %s %v", id, trigger, ok)
		}
		svc.runBackup(ctx, id, trigger, time.Time{})
		runs, err := svc.BackupRuns(ctx, admin, tg.ID, 0)
		if err != nil || len(runs) != 1 {
			t.Fatalf("runs %+v %v", runs, err)
		}
		run := runs[0]
		var parts []string
		for _, p := range run.Parts {
			parts = append(parts, p.Name)
		}
		if run.Status != store.BackupSucceeded || run.Error != "" || run.Files < 3 || run.Bytes == 0 || strings.Join(parts, ",") != "database,key,media" {
			t.Fatalf("run %+v", run)
		}
		snaps, err := svc.BackupSnapshots(ctx, admin, tg.ID)
		if err != nil || len(snaps) != 1 || snaps[0].ID != run.SnapshotID || len(snaps[0].Parts) != 3 {
			t.Fatalf("snapshots %+v %v", snaps, err)
		}
		// The backups open with the recovery key and hold the parts.
		ls, _ := openLocal(dir)
		r, err := repo.Open(ctx, ls, key, repo.Options{})
		if err != nil {
			t.Fatal(err)
		}
		sn, err := r.Snapshot(ctx, run.SnapshotID)
		if err != nil {
			t.Fatal(err)
		}
		wantDB := backup.DumpFile
		if st.File() != "" {
			wantDB = backup.DBFile
		}
		if !slices.Equal(sn.Parts, []string{wantDB, backup.SecretKeyFile, backup.MediaDir}) {
			t.Fatalf("parts %v", sn.Parts)
		}

		// A scheduled backup is due once its time passed after the place
		// was added.
		if _, _, _, ok := svc.nextBackup(ctx); ok {
			t.Fatal("nothing should be due")
		}
		later := time.Now().Add(48 * time.Hour)
		svc.now = func() time.Time { return later }
		id, trigger, slot, ok := svc.nextBackup(ctx)
		if !ok || id != tg.ID || trigger != triggerSchedule || slot.Hour() != 3 {
			t.Fatalf("next %s %s %v %v", id, trigger, slot, ok)
		}
		svc.runBackup(ctx, id, trigger, slot)
		if _, _, _, ok := svc.nextBackup(ctx); ok {
			t.Fatal("the slot should be taken")
		}
		svc.now = time.Now

		// Changes: name and schedule, and the settings must still lead to
		// the same backups.
		name := "Backup disk"
		got, err := svc.UpdateBackupTarget(ctx, admin, tg.ID, BackupTargetChange{Name: &name, Schedule: &BackupSchedule{Times: []string{"4:30", "01:00"}},
			Retention: &BackupRetention{Last: 3}})
		if err != nil || got.Name != name || strings.Join(got.Schedule.Times, " ") != "01:00 04:30" || got.Retention.Last != 3 {
			t.Fatalf("updated %+v %v", got, err)
		}
		elsewhere := target.Settings{Kind: target.Local, Dir: t.TempDir()}
		_, err = svc.UpdateBackupTarget(ctx, admin, tg.ID, BackupTargetChange{Settings: &elsewhere})
		wantKind(t, err, Conflict)
		_, err = svc.UpdateBackupTarget(ctx, admin, tg.ID, BackupTargetChange{Schedule: &BackupSchedule{Times: []string{"25:00"}}})
		wantKind(t, err, Invalid)
		if res, err := svc.TestBackupTarget(ctx, admin, tg.ID); err != nil || !res.OK || res.State != "ours" {
			t.Fatalf("test %+v %v", res, err)
		}

		// Removing keeps the backups; adding the place again takes them.
		if err := svc.RemoveBackupTarget(ctx, admin, tg.ID); err != nil {
			t.Fatal(err)
		}
		again, err := svc.AddBackupTarget(ctx, admin, NewBackupTarget{Name: "Again", Settings: target.Settings{Kind: target.Local, Dir: dir}})
		if err != nil || again.Target.RepositoryID != tg.RepositoryID {
			t.Fatalf("again %+v %v", again, err)
		}

		acts, _ := svc.Activities(ctx, admin, 50)
		var actions []string
		for _, a := range acts {
			if strings.HasPrefix(a.Action, "backup.") {
				actions = append(actions, a.Action)
			}
		}
		want := "backup.target_add,backup.target_remove,backup.target_update,backup.run,backup.run,backup.run_request,backup.target_add," +
			"backup.recovery_key_confirmed,backup.recovery_key_shown,backup.target_add"
		if strings.Join(actions, ",") != want {
			t.Fatalf("activity %v", actions)
		}
		for _, a := range acts {
			if strings.Contains(a.Detail, added.RecoveryKey) {
				t.Fatalf("the key is in the activity log: %+v", a)
			}
		}
	})
}

// A run that fails is recorded with a message for people; the secrets of
// the place are kept out of everything.
func TestBackupRunFails(t *testing.T) {
	ctx := context.Background()
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		svc, admin, _ := backupService(t, st)
		dir := t.TempDir()
		added, err := svc.AddBackupTarget(ctx, admin, NewBackupTarget{Name: "Disk", Settings: target.Settings{Kind: target.Local, Dir: dir}})
		if err != nil {
			t.Fatal(err)
		}
		os.RemoveAll(dir)
		svc.runBackup(ctx, added.Target.ID, triggerManual, time.Time{})
		runs, _ := svc.BackupRuns(ctx, admin, added.Target.ID, 0)
		if len(runs) != 1 || runs[0].Status != store.BackupFailed || !strings.Contains(runs[0].Error, "folder does not exist") {
			t.Fatalf("runs %+v", runs)
		}
	})
}

func TestParseTimes(t *testing.T) {
	got, err := parseTimes("15:30, 3:00 03:00")
	if err != nil || strings.Join(got, " ") != "03:00 15:30" {
		t.Fatalf("%v %v", got, err)
	}
	for _, bad := range []string{"24:00", "3", "03:60", "noon"} {
		if _, err := parseTimes(bad); err == nil {
			t.Errorf("%q passed", bad)
		}
	}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	if s := lastSlot([]string{"03:00", "12:00"}, now); s.Hour() != 3 || s.Day() != 7 {
		t.Errorf("last %v", s)
	}
	if s := nextSlot([]string{"03:00"}, now); s.Day() != 8 {
		t.Errorf("next %v", s)
	}
}

func TestBackupCode(t *testing.T) {
	c := target.Config{Secrets: target.Secrets{Password: "hunter22", SecretAccessKey: "AKSECRET"}}
	if got := scrubBackupError("sign-in with hunter22 and AKSECRET\nfailed", c, "KEY-1234"); got != "sign-in with [hidden] and [hidden] failed" {
		t.Errorf("scrub %q", got)
	}
	for err, want := range map[string]string{
		"ssh: unable to authenticate":                 codeSignIn,
		"sftp: connect: dial tcp: connection refused": codeUnreachable,
		"ssh: host key mismatch":                      codeHostKey,
		"local: stat /x: no such file or directory":   codeFolder,
		"write: no space left on device":              codeFull,
		"something nobody knows":                      "",
	} {
		if got := backupCode(errorString(err)); got != want {
			t.Errorf("%q: %q, want %q", err, got, want)
		}
	}
}

type errorString string

func (e errorString) Error() string { return string(e) }

// Backups to real servers: MinIO and an SFTP server from depot's test
// services (see TestStoragesOnServers); skipped without them.
func TestBackupsOnServers(t *testing.T) {
	services := serviceStorages(t)
	if len(services) == 0 {
		t.Skip("no test services (DEPOT_TEST_S3_ENDPOINT, DEPOT_TEST_SFTP_ADDR)")
	}
	ctx := context.Background()
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		svc, admin, _ := backupService(t, st)
		for kind, n := range services {
			set := n.Settings
			if kind == "s3" {
				set.Prefix += "/backups-" + strings.ToLower(randomString(6))
			} else {
				// Its own folder on the server, which must exist.
				dir := "backups-" + strings.ToLower(randomString(6))
				ls, err := target.Open(ctx, set, n.Secrets)
				if err != nil {
					t.Fatal(err)
				}
				ls.Put(ctx, dir+"/.keep", strings.NewReader("x"), 1, nil)
				ls.Close()
				set.Root += "/" + dir
			}
			added, err := svc.AddBackupTarget(ctx, admin, NewBackupTarget{Name: n.Name, Settings: set, Secrets: n.Secrets,
				Retention: &BackupRetention{Last: 5}})
			if err != nil {
				t.Fatalf("%s: %v", kind, err)
			}
			if res, err := svc.TestBackupTarget(ctx, admin, added.Target.ID); err != nil || res.State != "ours" {
				t.Fatalf("%s: test %+v %v", kind, res, err)
			}
			for range 2 {
				svc.runBackup(ctx, added.Target.ID, triggerManual, time.Time{})
			}
			runs, _ := svc.BackupRuns(ctx, admin, added.Target.ID, 0)
			// Incremental: the second backup does not upload the media again.
			if len(runs) != 2 || runs[0].Status != store.BackupSucceeded || runs[0].Parts[2].Name != "media" || runs[0].Parts[2].NewBytes != 0 {
				t.Fatalf("%s: runs %+v", kind, runs)
			}
			snaps, err := svc.BackupSnapshots(ctx, admin, added.Target.ID)
			if err != nil || len(snaps) != 2 {
				t.Fatalf("%s: snapshots %+v %v", kind, snaps, err)
			}
		}
	})
}
