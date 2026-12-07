package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ownlabs-dev/owncms/internal/backup"
	"github.com/ownlabs-dev/owncms/internal/backup/repo"
	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/target"
)

// Running backups, adapted from OwnMail. runBackups (started by Run) looks
// every minute for due backups and runs them, one at a time: "back up
// now" first, in the order asked, then scheduled ones. A backup runs in
// this process: the parts of the data directory (internal/backup) are
// streamed into the place's backups, then old backups are pruned with the
// place's retention, and the run is recorded. Progress is kept in memory
// only.

// Triggers of a run.
const (
	triggerSchedule = "schedule"
	triggerManual   = "manual"
)

const (
	// maxBackupTimes is how many times a day a place may be backed up.
	maxBackupTimes = 24
	// maxSkippedReported is how many left-out files a run names, and
	// maxSkippedPath how long each name may be.
	maxSkippedReported = 5
	maxSkippedPath     = 300
	// progressEvery is how often the progress of a part is updated.
	progressEvery = time.Second
)

// backupTick is how often runBackups looks for due backups (a variable for
// tests).
var backupTick = time.Minute

// Names of the parts of a run, as people see them.
const (
	partDatabase = "database"
	partKey      = "key"
	partMedia    = "media"
)

// partOf returns the part of a run a part of a snapshot belongs to.
func partOf(snapshotPart string) string {
	switch snapshotPart {
	case backup.DBFile, backup.DumpFile:
		return partDatabase
	case backup.SecretKeyFile:
		return partKey
	case backup.MediaDir:
		return partMedia
	}
	return ""
}

// backupRunner is the backup under way and the ones asked for.
type backupRunner struct {
	mu        sync.Mutex
	running   *runningBackup
	requested []string // place ids, in the order asked
	// wake makes runBackups look at once (one pending token).
	wake chan struct{}
}

type runningBackup struct {
	target, trigger string
	startedAt       time.Time
	progress        *BackupProgress
	cancel          context.CancelFunc
}

// state returns the run under way to the place (nil if none) and whether
// "back up now" waits for it.
func (r *backupRunner) state(id string) (*BackupRunning, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if b := r.running; b != nil && b.target == id {
		v := &BackupRunning{Trigger: b.trigger, StartedAt: b.startedAt}
		if b.progress != nil {
			p := *b.progress
			v.Progress = &p
		}
		return v, false
	}
	return nil, slices.Contains(r.requested, id)
}

// forget drops what is asked for a removed place and stops a backup to it.
func (r *backupRunner) forget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requested = slices.DeleteFunc(r.requested, func(t string) bool { return t == id })
	if b := r.running; b != nil && b.target == id {
		b.cancel()
	}
}

func (r *backupRunner) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// RunBackupNow starts a backup to a place at once, or right after the
// backup under way. It refuses while a backup to that place runs or was
// asked for already.
func (s *Service) RunBackupNow(ctx context.Context, a Actor, id string) (BackupTarget, error) {
	if err := s.needBackupAdmin(a); err != nil {
		return BackupTarget{}, err
	}
	b := s.backups
	if b.dataDir == "" {
		return BackupTarget{}, errorf(Conflict, "backups cannot run here")
	}
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return BackupTarget{}, err
	}
	r := &b.run
	r.mu.Lock()
	switch {
	case r.running != nil && r.running.target == id:
		r.mu.Unlock()
		return BackupTarget{}, errorf(Conflict, "a backup to this place is under way")
	case slices.Contains(r.requested, id):
		r.mu.Unlock()
		return BackupTarget{}, errorf(Conflict, "a backup to this place was asked for already and starts when the one under way ends")
	}
	r.requested = append(r.requested, id)
	r.mu.Unlock()
	r.poke()
	s.record(ctx, a, "backup.run_request", t.Name, "")
	return s.oneBackupTargetView(ctx, t)
}

// runBackups starts due backups until ctx ends; a backup under way is
// stopped with it.
func (s *Service) runBackups(ctx context.Context) {
	if s.backups.dataDir == "" || s.secrets == nil {
		return
	}
	tick := time.NewTicker(backupTick)
	defer tick.Stop()
	for {
		for ctx.Err() == nil {
			id, trigger, slot, ok := s.nextBackup(ctx)
			if !ok || !s.runBackup(ctx, id, trigger, slot) {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.backups.run.wake:
		}
	}
}

// nextBackup picks the next backup to run: the first asked for, else the
// place whose scheduled time passed longest ago. For a scheduled one,
// slot is its time.
func (s *Service) nextBackup(ctx context.Context) (id, trigger string, slot time.Time, ok bool) {
	r := &s.backups.run
	r.mu.Lock()
	if len(r.requested) > 0 {
		id = r.requested[0]
		r.mu.Unlock()
		return id, triggerManual, time.Time{}, true
	}
	r.mu.Unlock()
	list, err := s.store.BackupTargets(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("could not read the places for backups", "err", err)
		}
		return "", "", time.Time{}, false
	}
	now := s.now()
	for _, t := range list {
		last := lastSlot(strings.Fields(t.Schedule), now)
		from := t.CreatedAt
		if t.DueFrom != nil {
			from = *t.DueFrom
		}
		if last.IsZero() || !last.After(from) {
			continue
		}
		if !ok || last.Before(slot) {
			id, slot, ok = t.ID, last, true
		}
	}
	return id, triggerSchedule, slot, ok
}

// runBackup runs one backup to a place and records it. It returns false
// when it could not take the backup off the list of what is due (the
// database failed): runBackups then waits before it tries again.
func (s *Service) runBackup(ctx context.Context, id, trigger string, slot time.Time) (ok bool) {
	r := &s.backups.run
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	started := s.now()
	r.mu.Lock()
	if trigger == triggerManual {
		r.requested = slices.DeleteFunc(r.requested, func(t string) bool { return t == id })
	}
	r.running = &runningBackup{target: id, trigger: trigger, startedAt: started.UTC(), cancel: cancel}
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.running = nil
		r.mu.Unlock()
	}()

	t, err := s.store.BackupTarget(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return true
		}
		if ctx.Err() == nil {
			slog.Warn("could not read a place for backups", "err", err)
		}
		return trigger == triggerManual
	}
	run := store.BackupRun{ID: store.NewID(), TargetID: id, Trigger: trigger, StartedAt: started}
	c, key, res, err := s.doBackup(rctx, t, func(p BackupProgress) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.running != nil && r.running.target == id {
			r.running.progress = &p
		}
	})
	run.FinishedAt = s.now()
	// A scheduled time counts as taken once its backup ended, also when it
	// failed. A backup cut off by a stop, or by a crash before this point,
	// is not marked: it runs again when OwnCMS is back instead of a day
	// later.
	if trigger == triggerSchedule && ctx.Err() == nil {
		if _, err := s.store.UpdateBackupTarget(context.WithoutCancel(ctx), id, func(t *store.BackupTarget) error {
			t.DueFrom = &slot
			return nil
		}); err != nil && !errors.Is(err, store.ErrNotFound) {
			slog.Warn("could not record a scheduled backup", "err", err)
			defer func() { ok = false }()
		}
	}
	run.Status = store.BackupSucceeded
	code, cause := "", ""
	if res != nil {
		run.SnapshotID, run.Files, run.Bytes, run.NewBytes, run.Uploaded = res.sum.SnapshotID, res.sum.Files, res.sum.Bytes, res.sum.NewBytes, res.sum.Uploaded
		run.Pruned, run.Skipped, run.Parts = res.pruned, res.sum.Skipped, runParts(res.sum.Parts)
		for i, e := range res.sum.SkippedFirst {
			if i == maxSkippedReported {
				break
			}
			p, why := e.Path, e.Reason
			if len(p) > maxSkippedPath {
				p = p[:maxSkippedPath] + "…"
			}
			if len(why) > maxSkippedPath {
				why = why[:maxSkippedPath]
			}
			run.SkippedPaths = append(run.SkippedPaths, scrubBackupError(strings.ToValidUTF8(p, "�"), c, key))
			run.SkippedReasons = append(run.SkippedReasons, scrubBackupError(strings.ToValidUTF8(why, ""), c, key))
		}
		if res.pruneErr != nil {
			code, cause = codePruneFailed, backupCode(res.pruneErr)
			logTargetError("old backups could not be removed", cause, res.pruneErr.Error(), c, key, "place", t.Name)
		}
	}
	if err != nil {
		run.Status = store.BackupFailed
		switch {
		case ctx.Err() != nil:
			code = codeStopped
		case rctx.Err() != nil:
			return true // the place was removed
		default:
			if code = backupCode(err); code == "" {
				code = codeUnknown
			}
		}
		logTargetError("a backup failed", code, err.Error(), c, key, "place", t.Name)
	}
	run.Error = backupRunMessage(code, cause)
	wctx := context.WithoutCancel(ctx)
	added, err := s.store.AddBackupRun(wctx, run, backupKeepRuns)
	if err != nil {
		slog.Warn("could not record a backup run", "err", err)
		return true
	}
	if added {
		s.record(wctx, System, "backup.run", t.Name, backupRunDetail(run))
	}
	return true
}

// backupResult is what a backup did.
type backupResult struct {
	sum      repo.BackupSummary
	pruned   int
	pruneErr error
}

// doBackup backs the data directory up to t and prunes. It returns the
// place's settings and key (for scrubbing errors) and, once the backup is
// saved, its result.
func (s *Service) doBackup(ctx context.Context, t store.BackupTarget, progress func(BackupProgress)) (target.Config, string, *backupResult, error) {
	c, err := s.targetConfig(t)
	if err != nil {
		return c, "", nil, err
	}
	k, _, err := s.backupRecoveryKey(ctx, false)
	if err != nil {
		return c, "", nil, err
	}
	key := k.Reveal()
	if _, err := os.Stat(s.backups.dataDir); err != nil {
		return c, key, nil, withCode(codeReadData, err)
	}
	r, st, err := s.openRepo(ctx, c, k, true)
	if err != nil {
		return c, key, nil, err
	}
	defer st.Close()
	if r.ID() != t.RepositoryID {
		return c, key, nil, withCode(codeOtherBackups, errors.New("the place holds other backups than when it was added"))
	}
	// Leftovers of uploads a crash cut off; only a matter of space.
	if n, err := target.RemoveTemp(ctx, st); err != nil {
		slog.Warn("could not remove leftovers of interrupted uploads", "place", c.String(), "err", scrubBackupError(err.Error(), c, key))
	} else if n > 0 {
		slog.Info("removed leftovers of interrupted uploads", "place", c.String(), "count", n)
	}
	pt := &progressTracker{report: progress, now: s.now}
	sum, err := r.Backup(ctx, backup.Parts(ctx, s.backups.dataDir, s.store), repo.BackupOptions{Progress: pt.update})
	if err != nil {
		return c, key, nil, err
	}
	res := &backupResult{sum: sum}
	ret := BackupRetention{Last: t.KeepLast, Daily: t.KeepDaily, Weekly: t.KeepWeekly, Monthly: t.KeepMonthly}
	if ret.validate() == nil {
		p, err := r.Prune(ctx, ret.policy(), repo.PruneOptions{})
		res.pruned, res.pruneErr = len(p.Removed), err
	}
	return c, key, res, nil
}

// runParts are the sizes of the parts of a snapshot as parts of a run.
func runParts(list []repo.PartSummary) []BackupRunPart {
	out := []BackupRunPart{}
	for _, p := range list {
		name := partOf(p.Name)
		if name == "" {
			continue
		}
		out = append(out, BackupRunPart{Name: name, Files: p.Files, Bytes: p.Bytes, NewBytes: p.NewBytes})
	}
	return out
}

// progressTracker passes the progress of a backup on: at the start of
// every part and at most every progressEvery within one.
type progressTracker struct {
	report func(BackupProgress)
	now    func() time.Time
	mu     sync.Mutex
	part   string
	last   time.Time
}

func (p *progressTracker) update(b repo.BackupProgress) {
	p.mu.Lock()
	defer p.mu.Unlock()
	part := partOf(b.Part)
	if part == "" {
		return
	}
	now := p.now()
	if part == p.part && now.Sub(p.last) < progressEvery {
		return
	}
	p.part, p.last = part, now
	p.report(BackupProgress{Part: part, Files: b.Files, Bytes: b.Bytes, NewBytes: b.NewBytes, Uploaded: b.Uploaded, UpdatedAt: now.UTC()})
}

func backupRunDetail(r store.BackupRun) string {
	how := "scheduled"
	if r.Trigger == triggerManual {
		how = "asked for"
	}
	if r.Status == store.BackupFailed {
		return fmt.Sprintf("backup failed (%s): %s", how, r.Error)
	}
	d := fmt.Sprintf("backup %s (%s): %d files, %s; %s new, %s uploaded", r.SnapshotID, how, r.Files,
		byteSize(r.Bytes), byteSize(r.NewBytes), byteSize(r.Uploaded))
	if r.Pruned > 0 {
		d += fmt.Sprintf("; %d old backups removed", r.Pruned)
	}
	if r.Skipped > 0 {
		d += fmt.Sprintf("; %d files left out (they could not be read)", r.Skipped)
	}
	if r.Error != "" {
		d += "; " + r.Error
	}
	return d
}

func byteSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// ---- daily times ----

var timeRe = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)

// parseTimes reads daily times separated by spaces or commas ("03:00
// 15:30"), sorted and without repeats; "" is none.
func parseTimes(s string) ([]string, error) {
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' })
	if len(fields) > maxBackupTimes {
		return nil, fmt.Errorf("at most %d times a day", maxBackupTimes)
	}
	out := []string{}
	for _, f := range fields {
		if len(f) == 4 && f[1] == ':' {
			f = "0" + f
		}
		if !timeRe.MatchString(f) {
			if len(f) > 20 {
				f = f[:20] + "…"
			}
			return nil, fmt.Errorf("%q is not a time like 03:00", strings.ToValidUTF8(f, ""))
		}
		out = append(out, f)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func minutes(t string) int {
	h, _ := strconv.Atoi(t[:2])
	m, _ := strconv.Atoi(t[3:])
	return h*60 + m
}

func at(day time.Time, t string) time.Time {
	m := minutes(t)
	return time.Date(day.Year(), day.Month(), day.Day(), m/60, m%60, 0, 0, day.Location())
}

// lastSlot is the newest scheduled time at or before now (today or
// yesterday, in now's time zone); zero without times.
func lastSlot(times []string, now time.Time) time.Time {
	var last time.Time
	for _, day := range []time.Time{now.AddDate(0, 0, -1), now} {
		for _, t := range times {
			if !timeRe.MatchString(t) {
				continue
			}
			if s := at(day, t); !s.After(now) && s.After(last) {
				last = s
			}
		}
	}
	return last
}

// nextSlot is the first scheduled time after now; zero without times.
func nextSlot(times []string, now time.Time) time.Time {
	for _, day := range []time.Time{now, now.AddDate(0, 0, 1)} {
		for _, t := range times {
			if !timeRe.MatchString(t) {
				continue
			}
			if s := at(day, t); s.After(now) {
				return s
			}
		}
	}
	return time.Time{}
}
