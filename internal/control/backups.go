package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ownlabs-dev/depot"

	"github.com/ownlabs-dev/owncms/internal/backup/repo"
	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/target"
)

// Backups to places off the server (#15), adapted from OwnMail
// (internal/control/backups.go there). Admins of all sites, signed in with
// a password, add places (S3-compatible storage, SFTP, a folder on this
// server), set when backups run and which are kept, and can start one at
// once. OwnCMS backs up in its own process (backuprun.go): the parts of
// internal/backup go into the encrypted format of internal/backup/repo.
//
// The recovery key opens every backup of this instance. It is made when
// the first place is added and handed out (by AddBackupTarget, and by
// RecoveryKey) until an admin confirms it is kept safe
// (ConfirmRecoveryKey); otherwise it is kept only sealed in the database.
//
// Everything here needs a person signed in with a password who
// administers all sites: a place receives the secret key and every site's
// data, and its retention decides what survives.

// Purposes of sealed values; part of the stored format, never change them.
const (
	backupKeyPurpose = "owncms:backup:recovery-key"
)

// backupTargetPurpose binds the sealed secrets of a place to it.
func backupTargetPurpose(id string) string { return "owncms:backup-target:" + id }

const (
	// backupKeepRuns is how many runs of each place are kept.
	backupKeepRuns = 100
	// backupDefaultTime is when new places are backed up.
	backupDefaultTime = "03:00"
	// backupTimeout bounds setting a place up and testing it.
	backupTimeout     = 2 * time.Minute
	backupListTimeout = 5 * time.Minute
	maxBackupTargets  = 16
	// BackupCacheDir is the cache of backups below the data directory.
	BackupCacheDir = "backup-cache"
)

// backups is the backup state of the service.
type backups struct {
	// dataDir is what is backed up ("": backups cannot run here, tests);
	// cacheDir keeps the backup cache.
	dataDir, cacheDir string
	// mu serializes changes to places and the recovery key.
	mu sync.Mutex
	// run is the backup under way and the ones asked for (backuprun.go).
	run backupRunner
}

func newBackups(dataDir string) *backups {
	b := &backups{dataDir: dataDir, run: backupRunner{wake: make(chan struct{}, 1)}}
	if dataDir != "" {
		b.cacheDir = filepath.Join(dataDir, BackupCacheDir)
	}
	return b
}

// ---- types ----

// BackupSchedule is when a place is backed up: daily at Times (server
// time, "03:00"; none: only when asked).
type BackupSchedule struct {
	Times []string `json:"times"`
}

// BackupRetention is which backups are kept after each backup: the newest
// Last, and the newest of each of the last Daily days, Weekly weeks and
// Monthly months.
type BackupRetention struct {
	Last    int `json:"last"`
	Daily   int `json:"daily"`
	Weekly  int `json:"weekly"`
	Monthly int `json:"monthly"`
}

// defaultRetention keeps 7 daily, 4 weekly and 6 monthly backups.
var defaultRetention = BackupRetention{Daily: 7, Weekly: 4, Monthly: 6}

// maxKeep bounds each number of a retention.
const maxKeep = 10000

func (r BackupRetention) validate() error {
	for _, n := range []int{r.Last, r.Daily, r.Weekly, r.Monthly} {
		if n < 0 || n > maxKeep {
			return errorf(Invalid, "the numbers of backups to keep must be between 0 and %d", maxKeep)
		}
	}
	if r.Last+r.Daily+r.Weekly+r.Monthly == 0 {
		return errorf(Invalid, "keep at least one backup")
	}
	return nil
}

func (r BackupRetention) policy() repo.Policy {
	return repo.Policy{Last: r.Last, Daily: r.Daily, Weekly: r.Weekly, Monthly: r.Monthly}
}

// NewBackupTarget adds a place. Schedule and Retention are optional (daily
// at 03:00; 7 daily, 4 weekly, 6 monthly).
type NewBackupTarget struct {
	Name      string
	Settings  target.Settings
	Secrets   target.Secrets
	Schedule  *BackupSchedule
	Retention *BackupRetention
}

// BackupTargetChange changes a place; nil fields stay, empty secrets keep
// theirs (only while the settings sign in to the same place).
type BackupTargetChange struct {
	Name      *string
	Settings  *target.Settings
	Secrets   target.Secrets
	Schedule  *BackupSchedule
	Retention *BackupRetention
}

// BackupProgress is how far a backup under way is: the part being backed
// up and the counts so far over all parts.
type BackupProgress struct {
	Part      string    `json:"part"`
	Files     int64     `json:"files"`
	Bytes     int64     `json:"bytes"`
	NewBytes  int64     `json:"new_bytes"`
	Uploaded  int64     `json:"uploaded"`
	UpdatedAt time.Time `json:"updated_at"`
}

// BackupRunPart is the size of one part of a backup run.
type BackupRunPart = store.BackupRunPart

// BackupRun is one backup to a place.
type BackupRun struct {
	ID         string    `json:"id"`
	Trigger    string    `json:"trigger"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	SnapshotID string    `json:"snapshot_id"`
	Files      int64     `json:"files"`
	Bytes      int64     `json:"bytes"`
	NewBytes   int64     `json:"new_bytes"`
	Uploaded   int64     `json:"uploaded"`
	Pruned     int       `json:"pruned"`
	Error      string    `json:"error"`
	// Skipped is how many files the backup left out (they could not be
	// read); the rest is saved. SkippedFirst names the first few.
	Skipped      int64           `json:"skipped"`
	SkippedFirst []BackupSkipped `json:"skipped_first"`
	Parts        []BackupRunPart `json:"parts"`
}

// BackupSkipped is a file a backup left out, and why.
type BackupSkipped struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// BackupRunning is a run under way. Progress is nil until the backup
// first reports it.
type BackupRunning struct {
	Trigger   string          `json:"trigger"`
	StartedAt time.Time       `json:"started_at"`
	Progress  *BackupProgress `json:"progress"`
}

// BackupTarget is what callers see of a place. Secrets never leave
// OwnCMS: SecretsSet only names which are stored.
type BackupTarget struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	Settings     target.Settings `json:"settings"`
	SecretsSet   []string        `json:"secrets_set"`
	RepositoryID string          `json:"repository_id"`
	Schedule     BackupSchedule  `json:"schedule"`
	Retention    BackupRetention `json:"retention"`
	// NextRun is the next scheduled backup (nil without times).
	NextRun     *time.Time `json:"next_run"`
	LastRun     *BackupRun `json:"last_run"`
	LastSuccess *BackupRun `json:"last_success"`
	// Running is the run under way; Requested: "back up now" waits for
	// another backup to end.
	Running   *BackupRunning `json:"running"`
	Requested bool           `json:"requested"`
	CreatedBy string         `json:"created_by"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// BackupStatus is everything the backup page shows.
type BackupStatus struct {
	// Scheduled: schedules and "back up now" work here.
	Scheduled bool `json:"scheduled"`
	// Postgres: the data is in Postgres (the database is backed up as a
	// dump rather than a copy of the file).
	Postgres bool `json:"postgres"`
	// ExternalMedia counts the media kept on storages other than the data
	// directory, which backups do not hold.
	ExternalMedia int64 `json:"external_media"`
	// RecoveryKeyUnconfirmed: places use the recovery key, but no admin
	// confirmed yet that it is kept safe; RecoveryKey still hands it out.
	RecoveryKeyUnconfirmed bool           `json:"recovery_key_unconfirmed"`
	Targets                []BackupTarget `json:"targets"`
}

// BackupTargetAdded is a new place. RecoveryKey is set while no admin
// confirmed the recovery key: keep it somewhere other than the server,
// then confirm; after that it is never shown again.
type BackupTargetAdded struct {
	Target      BackupTarget `json:"target"`
	RecoveryKey string       `json:"recovery_key,omitempty"`
}

// BackupTestResult is the result of testing a place's connection. State is
// "empty" (no backups there), "ours" (backups this instance's recovery key
// opens) or "other" (backups made with another recovery key).
type BackupTestResult struct {
	OK    bool   `json:"ok"`
	State string `json:"state,omitempty"`
	Error string `json:"error,omitempty"`
}

// BackupSnapshot is one backup on a place.
type BackupSnapshot struct {
	ID    string    `json:"id"`
	Time  time.Time `json:"time"`
	Host  string    `json:"host"`
	Parts []string  `json:"parts"`
	Files int64     `json:"files"`
	Bytes int64     `json:"bytes"`
	// Error: the backup's list of files could not be read.
	Error string `json:"error,omitempty"`
}

// ---- permissions and plumbing ----

func (s *Service) needBackupAdmin(a Actor) error {
	if err := needSession(a, "managing backups"); err != nil {
		return err
	}
	if err := needInstanceAdmin(a); err != nil {
		return err
	}
	if s.secrets == nil {
		return errorf(Unavailable, "backups need the secret key (secret.key in the data directory)")
	}
	return nil
}

// backupConfigOf checks a place's settings; secrets left empty come from
// old (nil: none) while they sign in to the same place. A saved secret
// never goes to a new address, user or account: that would hand it to
// whoever runs the new place.
func (s *Service) backupConfigOf(set target.Settings, sec target.Secrets, old *target.Config) (target.Config, error) {
	c := target.Config{Settings: set.Clean(), Secrets: sec}
	if old != nil && old.Settings.Kind == c.Settings.Kind {
		next := c.Secrets.Merge(old.Secrets)
		switch c.Settings.Kind {
		case target.S3:
			if c.Secrets.SecretAccessKey == "" && old.Secrets.SecretAccessKey != "" && !target.SameS3(c.Settings, old.Settings) {
				return target.Config{}, errorf(Invalid, "the storage or its access key changed: enter the secret key again")
			}
		case target.SFTP:
			if c.Secrets.Password == "" && c.Secrets.PrivateKey == "" && (old.Secrets.Password != "" || old.Secrets.PrivateKey != "") &&
				!target.SameSFTP(c.Settings, old.Settings) {
				return target.Config{}, errorf(Invalid, "the server, its public keys, the user name or the folder changed: enter the password or key again")
			}
		}
		c.Secrets = next
	}
	for _, v := range append([]string{c.Settings.Endpoint, c.Settings.Region, c.Settings.Bucket, c.Settings.Prefix, c.Settings.AccessKeyID,
		c.Settings.Addr, c.Settings.User, c.Settings.Root, c.Settings.Dir}, c.Secrets.Values()...) {
		if len(v) > 64<<10 {
			return target.Config{}, errorf(Invalid, "a setting is too long")
		}
	}
	if msg := c.Settings.Validate(c.Secrets, true); msg != "" {
		return target.Config{}, errorf(Invalid, "%s", msg)
	}
	if c.Settings.Kind == target.Local {
		if err := s.checkLocalDir(c.Settings.Dir); err != nil {
			return target.Config{}, err
		}
	}
	return c, nil
}

// checkLocalDir: the folder of a local place exists, is a folder, and is
// not inside the data directory (backups would back themselves up).
func (s *Service) checkLocalDir(dir string) error {
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		return errorf(Invalid, "the folder does not exist on this server; create it first")
	}
	data := s.backups.dataDir
	if data == "" {
		return nil
	}
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	rel, err := filepath.Rel(real(data), real(dir))
	if err == nil && (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))) {
		return errorf(Invalid, "the folder must not be inside the data directory; choose a folder elsewhere, ideally on another disk")
	}
	return nil
}

// sealTarget returns the settings without secrets (JSON) and the sealed
// secrets of the place with the id.
func (s *Service) sealTarget(id string, c target.Config) (string, string, error) {
	pub, err := json.Marshal(c.Settings)
	if err != nil {
		return "", "", err
	}
	sec, err := json.Marshal(c.Secrets)
	if err != nil {
		return "", "", err
	}
	defer clear(sec)
	return string(pub), s.secrets.SealString(string(sec), backupTargetPurpose(id)), nil
}

// targetConfig puts a stored place's settings and secrets together.
func (s *Service) targetConfig(t store.BackupTarget) (target.Config, error) {
	var c target.Config
	if err := json.Unmarshal([]byte(t.Settings), &c.Settings); err != nil {
		return c, fmt.Errorf("backup target %s: stored settings: %w", t.ID, err)
	}
	if t.Secret == "" {
		return c, nil
	}
	plain, err := s.secrets.OpenString(t.Secret, backupTargetPurpose(t.ID))
	if err != nil {
		return c, fmt.Errorf("backup target %s: the secrets do not open (was secret.key replaced?)", t.ID)
	}
	if err := json.Unmarshal([]byte(plain), &c.Secrets); err != nil {
		return c, fmt.Errorf("backup target %s: stored secrets: %w", t.ID, err)
	}
	return c, nil
}

// backupRecoveryKey returns the recovery key and whether it was confirmed;
// with create, it makes and stores one if there is none.
func (s *Service) backupRecoveryKey(ctx context.Context, create bool) (repo.RecoveryKey, bool, error) {
	sealed, confirmed, err := s.store.BackupKey(ctx)
	if errors.Is(err, store.ErrNotFound) && create {
		k := repo.NewRecoveryKey()
		if err := s.store.PutBackupKey(ctx, s.secrets.SealString(k.Reveal(), backupKeyPurpose)); err != nil {
			return repo.RecoveryKey{}, false, err
		}
		return k, false, nil
	}
	if err != nil {
		return repo.RecoveryKey{}, false, err
	}
	plain, err := s.secrets.OpenString(sealed, backupKeyPurpose)
	if err != nil {
		return repo.RecoveryKey{}, false, errors.New("the recovery key does not open (was secret.key replaced?)")
	}
	k, err := repo.ParseRecoveryKey(plain)
	if err != nil {
		return repo.RecoveryKey{}, false, errors.New("the stored recovery key is damaged")
	}
	return k, confirmed, nil
}

// backupHost names this instance in snapshots and locks.
func backupHost() string {
	h, _ := os.Hostname()
	return h
}

// backupTest is what testing a place found.
type backupTest struct {
	// SetUp: the place holds backups (a config).
	SetUp bool
	// Opens: the key opens them; RepositoryID is then their id.
	Opens        bool
	RepositoryID string
}

// testTarget checks a place: with write, it writes, reads and deletes a
// small object; then it tells whether backups are there and, with key,
// whether key opens them.
func testTarget(ctx context.Context, c target.Config, key *repo.RecoveryKey, write bool) (backupTest, error) {
	var res backupTest
	st, err := target.Open(ctx, c.Settings, c.Secrets)
	if err != nil {
		return res, err
	}
	defer st.Close()
	if write {
		name := "owncms-check-" + strings.ToLower(randomString(9))
		if err := target.Probe(ctx, st, name, []byte("OwnCMS checks that it can keep backups here.\n")); err != nil {
			return res, err
		}
	}
	// "config" is the name of a place's settings in the backup format.
	if _, err := st.Stat(ctx, "config"); err == nil {
		res.SetUp = true
	} else if !errors.Is(err, depot.ErrNotFound) {
		return res, err
	}
	if res.SetUp && key != nil {
		r, err := repo.Open(ctx, st, *key, repo.Options{})
		switch {
		case err == nil:
			res.Opens, res.RepositoryID = true, r.ID()
		case !errors.Is(err, repo.ErrWrongKey):
			return res, err
		}
	}
	return res, nil
}

// openRepo connects to a place and opens the backups there with key. The
// caller closes the store.
func (s *Service) openRepo(ctx context.Context, c target.Config, key repo.RecoveryKey, cache bool) (*repo.Repo, target.Store, error) {
	st, err := target.Open(ctx, c.Settings, c.Secrets)
	if err != nil {
		return nil, nil, err
	}
	opts := repo.Options{Host: backupHost()}
	if cache && s.backups.cacheDir != "" {
		if err := os.MkdirAll(s.backups.cacheDir, 0o700); err != nil {
			slog.Warn("no backup cache; every file is read in full", "err", err)
		} else {
			opts.CacheDir = s.backups.cacheDir
		}
	}
	r, err := repo.Open(ctx, st, key, opts)
	if err != nil {
		st.Close()
		return nil, nil, err
	}
	return r, st, nil
}

// ---- views ----

func backupRunView(r *store.BackupRun) *BackupRun {
	if r == nil {
		return nil
	}
	parts := slices.Clone(r.Parts)
	if parts == nil {
		parts = []BackupRunPart{}
	}
	v := &BackupRun{ID: r.ID, Trigger: r.Trigger, Status: r.Status, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt,
		SnapshotID: r.SnapshotID, Files: r.Files, Bytes: r.Bytes, NewBytes: r.NewBytes, Uploaded: r.Uploaded,
		Pruned: r.Pruned, Error: r.Error, Skipped: r.Skipped, SkippedFirst: []BackupSkipped{}, Parts: parts}
	for i, p := range r.SkippedPaths {
		e := BackupSkipped{Path: p}
		if i < len(r.SkippedReasons) {
			e.Reason = r.SkippedReasons[i]
		}
		v.SkippedFirst = append(v.SkippedFirst, e)
	}
	return v
}

func (s *Service) backupTargetView(t store.BackupTarget, last, lastOK *store.BackupRun, now time.Time) BackupTarget {
	v := BackupTarget{ID: t.ID, Name: t.Name, RepositoryID: t.RepositoryID,
		Schedule:  BackupSchedule{Times: strings.Fields(t.Schedule)},
		Retention: BackupRetention{Last: t.KeepLast, Daily: t.KeepDaily, Weekly: t.KeepWeekly, Monthly: t.KeepMonthly},
		LastRun:   backupRunView(last), LastSuccess: backupRunView(lastOK),
		CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, SecretsSet: []string{}}
	if v.Schedule.Times == nil {
		v.Schedule.Times = []string{}
	}
	if c, err := s.targetConfig(t); err == nil {
		v.Settings, v.Description, v.SecretsSet = c.Settings, c.Settings.Describe(), c.Secrets.Names()
	} else {
		slog.Warn("could not read a place for backups", "target", t.ID, "err", err)
		v.Settings = target.Settings{Kind: t.Kind}
	}
	if s.backups.dataDir != "" {
		if next := nextSlot(v.Schedule.Times, now); !next.IsZero() {
			v.NextRun = &next
		}
	}
	v.Running, v.Requested = s.backups.run.state(t.ID)
	return v
}

func (s *Service) backupTargetByID(ctx context.Context, id string) (store.BackupTarget, error) {
	t, err := s.store.BackupTarget(ctx, id)
	if err != nil {
		return store.BackupTarget{}, storeError(err)
	}
	return t, nil
}

func (s *Service) oneBackupTargetView(ctx context.Context, t store.BackupTarget) (BackupTarget, error) {
	last, lastOK, err := s.store.LastBackupRuns(ctx, []string{t.ID})
	if err != nil {
		return BackupTarget{}, storeError(err)
	}
	return s.backupTargetView(t, last[t.ID], lastOK[t.ID], s.now()), nil
}

// ---- operations ----

// BackupStatus returns the places with their schedule, retention, last
// runs and what runs now.
func (s *Service) BackupStatus(ctx context.Context, a Actor) (BackupStatus, error) {
	if err := s.needBackupAdmin(a); err != nil {
		return BackupStatus{}, err
	}
	list, err := s.store.BackupTargets(ctx)
	if err != nil {
		return BackupStatus{}, storeError(err)
	}
	ids := make([]string, 0, len(list))
	for _, t := range list {
		ids = append(ids, t.ID)
	}
	last, lastOK, err := s.store.LastBackupRuns(ctx, ids)
	if err != nil {
		return BackupStatus{}, storeError(err)
	}
	_, confirmed, kerr := s.store.BackupKey(ctx)
	if kerr != nil && !errors.Is(kerr, store.ErrNotFound) {
		return BackupStatus{}, storeError(kerr)
	}
	elsewhere, err := s.store.MediaElsewhere(ctx)
	if err != nil {
		return BackupStatus{}, storeError(err)
	}
	now := s.now()
	out := BackupStatus{Scheduled: s.backups.dataDir != "", Postgres: s.store.Postgres(), ExternalMedia: elsewhere,
		RecoveryKeyUnconfirmed: kerr == nil && !confirmed && len(list) > 0, Targets: []BackupTarget{}}
	for _, t := range list {
		out.Targets = append(out.Targets, s.backupTargetView(t, last[t.ID], lastOK[t.ID], now))
	}
	return out, nil
}

// BackupTarget returns one place.
func (s *Service) BackupTarget(ctx context.Context, a Actor, id string) (BackupTarget, error) {
	if err := s.needBackupAdmin(a); err != nil {
		return BackupTarget{}, err
	}
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return BackupTarget{}, err
	}
	return s.oneBackupTargetView(ctx, t)
}

// TestBackupSettings checks settings before a place is added: it writes,
// reads and deletes a small object there and tells whether backups are
// there already. A failed connection is a result, not an error.
func (s *Service) TestBackupSettings(ctx context.Context, a Actor, set target.Settings, sec target.Secrets) (BackupTestResult, error) {
	if err := s.needBackupAdmin(a); err != nil {
		return BackupTestResult{}, err
	}
	c, err := s.backupConfigOf(set, sec, nil)
	if err != nil {
		return BackupTestResult{}, err
	}
	var key *repo.RecoveryKey
	if k, _, err := s.backupRecoveryKey(ctx, false); err == nil {
		key = &k
	} else if !errors.Is(err, store.ErrNotFound) {
		return BackupTestResult{}, newError(Internal, err)
	}
	return s.testBackup(ctx, c, key, true), nil
}

func (s *Service) testBackup(ctx context.Context, c target.Config, key *repo.RecoveryKey, write bool) BackupTestResult {
	ctx, cancel := context.WithTimeout(ctx, backupTimeout)
	defer cancel()
	res, err := testTarget(ctx, c, key, write)
	if err != nil {
		return BackupTestResult{Error: backupFailure(err, c, revealed(key)...).Msg}
	}
	out := BackupTestResult{OK: true, State: "empty"}
	if res.SetUp {
		out.State = "other"
		if res.Opens {
			out.State = "ours"
		}
	}
	return out
}

// revealed is the written form of key for scrubbing (none without one).
func revealed(key *repo.RecoveryKey) []string {
	if key == nil {
		return nil
	}
	return []string{key.Reveal()}
}

// TestBackupTarget tests a stored place's connection. A place that no
// longer holds its backups fails the test.
func (s *Service) TestBackupTarget(ctx context.Context, a Actor, id string) (BackupTestResult, error) {
	if err := s.needBackupAdmin(a); err != nil {
		return BackupTestResult{}, err
	}
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return BackupTestResult{}, err
	}
	c, err := s.targetConfig(t)
	if err != nil {
		return BackupTestResult{}, newError(Internal, err)
	}
	k, _, err := s.backupRecoveryKey(ctx, false)
	if err != nil {
		return BackupTestResult{}, newError(Internal, err)
	}
	res := s.testBackup(ctx, c, &k, true)
	if res.OK && res.State != "ours" {
		res = BackupTestResult{State: res.State, Error: "the connection works, but the backups of this place are not there"}
	}
	return res, nil
}

// AddBackupTarget sets an empty place up and adds it. The first place
// makes the recovery key, which comes back in the result until an admin
// confirms it is kept safe (ConfirmRecoveryKey). Once the place is added,
// it answers no error, so the key is never lost in a failed answer. A
// place that holds backups made with this instance's recovery key (one
// that was removed and is added again) is taken as it is.
func (s *Service) AddBackupTarget(ctx context.Context, a Actor, n NewBackupTarget) (BackupTargetAdded, error) {
	if err := s.needBackupAdmin(a); err != nil {
		return BackupTargetAdded{}, err
	}
	name, err := shortName(n.Name, "place for backups")
	if err != nil {
		return BackupTargetAdded{}, err
	}
	c, err := s.backupConfigOf(n.Settings, n.Secrets, nil)
	if err != nil {
		return BackupTargetAdded{}, err
	}
	sched := BackupSchedule{Times: []string{backupDefaultTime}}
	if n.Schedule != nil {
		if sched, err = backupSchedule(*n.Schedule); err != nil {
			return BackupTargetAdded{}, err
		}
	}
	ret := defaultRetention
	if n.Retention != nil {
		if err := n.Retention.validate(); err != nil {
			return BackupTargetAdded{}, err
		}
		ret = *n.Retention
	}

	b := s.backups
	b.mu.Lock()
	defer b.mu.Unlock()
	if count, err := s.store.CountBackupTargets(ctx); err != nil {
		return BackupTargetAdded{}, storeError(err)
	} else if count >= maxBackupTargets {
		return BackupTargetAdded{}, errorf(Conflict, "at most %d places for backups", maxBackupTargets)
	}
	k, confirmed, err := s.backupRecoveryKey(ctx, true)
	if err != nil {
		return BackupTargetAdded{}, newError(Internal, err)
	}
	ictx, cancel := context.WithTimeout(ctx, backupTimeout)
	defer cancel()
	repoID, adopted, err := s.initTarget(ictx, c, k)
	if err != nil {
		return BackupTargetAdded{}, err
	}
	id := store.NewID()
	pub, sealed, err := s.sealTarget(id, c)
	if err != nil {
		return BackupTargetAdded{}, newError(Internal, err)
	}
	now := s.now()
	t, err := s.store.AddBackupTarget(ctx, store.BackupTarget{ID: id, Name: name, Kind: c.Settings.Kind, Settings: pub, Secret: sealed,
		RepositoryID: repoID, Schedule: strings.Join(sched.Times, " "), KeepLast: ret.Last, KeepDaily: ret.Daily,
		KeepWeekly: ret.Weekly, KeepMonthly: ret.Monthly, DueFrom: &now, CreatedBy: a.label()})
	if err != nil {
		return BackupTargetAdded{}, storeError(err)
	}
	out := BackupTargetAdded{}
	if !confirmed {
		out.RecoveryKey = k.Reveal()
	}
	detail := c.String()
	if adopted {
		detail += ", with the backups already there"
	}
	if out.RecoveryKey != "" {
		detail += "; the recovery key was shown and waits to be confirmed as kept safe"
	}
	s.record(ctx, a, "backup.target_add", name, detail)
	if out.Target, err = s.oneBackupTargetView(ctx, t); err != nil {
		out.Target = s.backupTargetView(t, nil, nil, s.now())
	}
	return out, nil
}

// initTarget sets the place up with key, or takes it as it is when it
// holds backups key opens.
func (s *Service) initTarget(ctx context.Context, c target.Config, k repo.RecoveryKey) (repoID string, adopted bool, _ error) {
	st, err := target.Open(ctx, c.Settings, c.Secrets)
	if err != nil {
		return "", false, backupFailure(err, c, k.Reveal())
	}
	defer st.Close()
	opts := repo.Options{Host: backupHost()}
	r, err := repo.Init(ctx, st, k, opts)
	if errors.Is(err, repo.ErrExists) {
		adopted = true
		r, err = repo.Open(ctx, st, k, opts)
		if errors.Is(err, repo.ErrWrongKey) {
			return "", false, errorf(Conflict, "this place holds backups made with another recovery key; choose an empty place (another bucket, prefix or folder)")
		}
	}
	if err != nil {
		return "", false, backupFailure(err, c, k.Reveal())
	}
	return r.ID(), adopted, nil
}

// RecoveryKey hands out the recovery key while no admin confirmed that it
// is kept safe; after that it is not found. Every time it is handed out
// the activity log says so (never the key).
func (s *Service) RecoveryKey(ctx context.Context, a Actor) (string, error) {
	if err := s.needBackupAdmin(a); err != nil {
		return "", err
	}
	k, confirmed, err := s.backupRecoveryKey(ctx, false)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return "", errorf(NotFound, "no recovery key was made yet; it is made with the first place for backups")
	case err != nil:
		return "", newError(Internal, err)
	case confirmed:
		return "", errorf(NotFound, "the recovery key was confirmed as kept safe and is not shown again")
	}
	s.record(ctx, a, "backup.recovery_key_shown", "recovery key", "shown; nobody confirmed yet that it is kept safe")
	return k.Reveal(), nil
}

// ConfirmRecoveryKey records that an admin keeps the recovery key safe;
// from then on it is never handed out again.
func (s *Service) ConfirmRecoveryKey(ctx context.Context, a Actor) error {
	if err := s.needBackupAdmin(a); err != nil {
		return err
	}
	b := s.backups
	b.mu.Lock()
	defer b.mu.Unlock()
	_, confirmed, err := s.store.BackupKey(ctx)
	if err != nil {
		return storeError(err)
	}
	if confirmed {
		return nil
	}
	if err := s.store.ConfirmBackupKey(ctx); err != nil {
		return storeError(err)
	}
	s.record(ctx, a, "backup.recovery_key_confirmed", "recovery key", "confirmed as kept safe; it is not shown again")
	return nil
}

// UpdateBackupTarget changes a place: its name, settings (new secrets,
// another address: they must still lead to its backups), schedule or
// retention. Times of a new schedule that passed already today wait for
// tomorrow.
func (s *Service) UpdateBackupTarget(ctx context.Context, a Actor, id string, ch BackupTargetChange) (BackupTarget, error) {
	if err := s.needBackupAdmin(a); err != nil {
		return BackupTarget{}, err
	}
	b := s.backups
	b.mu.Lock()
	defer b.mu.Unlock()
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return BackupTarget{}, err
	}
	name := t.Name
	if ch.Name != nil {
		if name, err = shortName(*ch.Name, "place for backups"); err != nil {
			return BackupTarget{}, err
		}
	}
	var sched *BackupSchedule
	if ch.Schedule != nil {
		v, err := backupSchedule(*ch.Schedule)
		if err != nil {
			return BackupTarget{}, err
		}
		sched = &v
	}
	if ch.Retention != nil {
		if err := ch.Retention.validate(); err != nil {
			return BackupTarget{}, err
		}
	}
	var newCfg *target.Config
	if ch.Settings != nil || ch.Secrets != (target.Secrets{}) {
		old, err := s.targetConfig(t)
		if err != nil {
			return BackupTarget{}, newError(Internal, err)
		}
		set := old.Settings
		if ch.Settings != nil {
			set = *ch.Settings
		}
		if set.Kind != old.Settings.Kind {
			return BackupTarget{}, errorf(Invalid, "the kind of a place cannot change; add another place instead")
		}
		c, err := s.backupConfigOf(set, ch.Secrets, &old)
		if err != nil {
			return BackupTarget{}, err
		}
		k, _, err := s.backupRecoveryKey(ctx, false)
		if err != nil {
			return BackupTarget{}, newError(Internal, err)
		}
		tctx, cancel := context.WithTimeout(ctx, backupTimeout)
		res, err := testTarget(tctx, c, &k, true)
		cancel()
		if err != nil {
			return BackupTarget{}, backupFailure(err, c, k.Reveal())
		}
		if !res.Opens || res.RepositoryID != t.RepositoryID {
			return BackupTarget{}, errorf(Conflict, "the connection works, but these settings do not lead to the backups of this place")
		}
		newCfg = &c
	}
	var pub, sealed string
	if newCfg != nil {
		if pub, sealed, err = s.sealTarget(id, *newCfg); err != nil {
			return BackupTarget{}, newError(Internal, err)
		}
	}
	now := s.now()
	t, err = s.store.UpdateBackupTarget(ctx, id, func(row *store.BackupTarget) error {
		row.Name = name
		if newCfg != nil {
			row.Settings, row.Secret = pub, sealed
		}
		if sched != nil {
			if row.Schedule != strings.Join(sched.Times, " ") {
				row.DueFrom = &now
			}
			row.Schedule = strings.Join(sched.Times, " ")
		}
		if r := ch.Retention; r != nil {
			row.KeepLast, row.KeepDaily, row.KeepWeekly, row.KeepMonthly = r.Last, r.Daily, r.Weekly, r.Monthly
		}
		return nil
	})
	if err != nil {
		return BackupTarget{}, storeError(err)
	}
	var changes []string
	if ch.Name != nil {
		changes = append(changes, "name "+name)
	}
	if newCfg != nil {
		changes = append(changes, "settings: "+newCfg.String())
	}
	if sched != nil {
		if len(sched.Times) == 0 {
			changes = append(changes, "only when asked")
		} else {
			changes = append(changes, "daily at "+strings.Join(sched.Times, ", "))
		}
	}
	if r := ch.Retention; r != nil {
		changes = append(changes, fmt.Sprintf("keep the newest %d, %d daily, %d weekly, %d monthly", r.Last, r.Daily, r.Weekly, r.Monthly))
	}
	if len(changes) > 0 {
		s.record(ctx, a, "backup.target_update", name, strings.Join(changes, "; "))
	}
	return s.oneBackupTargetView(ctx, t)
}

func backupSchedule(in BackupSchedule) (BackupSchedule, error) {
	times, err := parseTimes(strings.Join(in.Times, " "))
	if err != nil {
		return BackupSchedule{}, errorf(Invalid, "%s", err)
	}
	return BackupSchedule{Times: times}, nil
}

// RemoveBackupTarget removes a place. The backups on it stay there; a
// backup to it under way is stopped.
func (s *Service) RemoveBackupTarget(ctx context.Context, a Actor, id string) error {
	if err := s.needBackupAdmin(a); err != nil {
		return err
	}
	b := s.backups
	b.mu.Lock()
	defer b.mu.Unlock()
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteBackupTarget(ctx, id); err != nil {
		return storeError(err)
	}
	b.run.forget(id)
	s.record(ctx, a, "backup.target_remove", t.Name, "the backups on it were kept")
	return nil
}

// BackupSnapshots lists the backups on a place, newest first.
func (s *Service) BackupSnapshots(ctx context.Context, a Actor, id string) ([]BackupSnapshot, error) {
	if err := s.needBackupAdmin(a); err != nil {
		return nil, err
	}
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	c, err := s.targetConfig(t)
	if err != nil {
		return nil, newError(Internal, err)
	}
	k, _, err := s.backupRecoveryKey(ctx, false)
	if err != nil {
		return nil, newError(Internal, err)
	}
	lctx, cancel := context.WithTimeout(ctx, backupListTimeout)
	defer cancel()
	r, st, err := s.openRepo(lctx, c, k, false)
	if err != nil {
		return nil, backupFailure(err, c, k.Reveal())
	}
	defer st.Close()
	infos, err := r.Snapshots(lctx)
	if err != nil {
		return nil, backupFailure(err, c, k.Reveal())
	}
	out := []BackupSnapshot{}
	for _, info := range infos {
		row := BackupSnapshot{ID: info.ID, Time: info.Time, Parts: []string{}}
		sn, err := r.Snapshot(lctx, info.ID)
		if err != nil {
			if lctx.Err() != nil {
				return nil, backupFailure(lctx.Err(), c, k.Reveal())
			}
			logTargetError("a backup on a place cannot be read", backupCode(err), err.Error(), c, k.Reveal())
			row.Error = "this backup cannot be read; the server log has the details"
		} else {
			row.Host, row.Files, row.Bytes = sn.Host, sn.Files, sn.Bytes
			row.Parts = append(row.Parts, sn.Parts...)
		}
		out = append(out, row)
	}
	slices.SortStableFunc(out, func(x, y BackupSnapshot) int { return y.Time.Compare(x.Time) })
	return out, nil
}

// BackupRuns returns the runs of a place, newest first (at most limit,
// 1 to 100; 0 means 20).
func (s *Service) BackupRuns(ctx context.Context, a Actor, id string, limit int) ([]BackupRun, error) {
	if err := s.needBackupAdmin(a); err != nil {
		return nil, err
	}
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > backupKeepRuns {
		return nil, errorf(Invalid, "limit must be between 1 and %d", backupKeepRuns)
	}
	if _, err := s.backupTargetByID(ctx, id); err != nil {
		return nil, err
	}
	runs, err := s.store.BackupRuns(ctx, id, limit)
	if err != nil {
		return nil, storeError(err)
	}
	out := make([]BackupRun, 0, len(runs))
	for i := range runs {
		out = append(out, *backupRunView(&runs[i]))
	}
	return out, nil
}
