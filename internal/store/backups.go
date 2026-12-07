package store

import (
	"context"
	"errors"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// Backup targets, their runs and the recovery key (#15). The store keeps
// what internal/control hands it; secrets arrive sealed.

// Statuses of a backup run.
const (
	BackupSucceeded = "succeeded"
	BackupFailed    = "failed"
)

// backupKeyID is the id of the one recovery key row.
const backupKeyID = "recovery"

// BackupTarget is a place backups go to; see backupTargetRow.
type BackupTarget struct {
	ID           string
	Name         string
	Kind         string
	Settings     string
	Secret       string
	RepositoryID string
	Schedule     string
	KeepLast     int
	KeepDaily    int
	KeepWeekly   int
	KeepMonthly  int
	// DueFrom: scheduled times at or before it are done (or came before
	// the target or its schedule); nil means its creation time.
	DueFrom   *time.Time
	CreatedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// BackupRunPart is the size of one part of a backup run.
type BackupRunPart struct {
	Name     string `json:"name"`
	Files    int64  `json:"files"`
	Bytes    int64  `json:"bytes"`
	NewBytes int64  `json:"new_bytes"`
}

// BackupRun is one backup to a target; see backupRunRow.
type BackupRun struct {
	ID             string
	TargetID       string
	Trigger        string
	Status         string
	StartedAt      time.Time
	FinishedAt     time.Time
	SnapshotID     string
	Files          int64
	Bytes          int64
	NewBytes       int64
	Uploaded       int64
	Pruned         int
	Error          string
	Skipped        int64
	SkippedPaths   []string
	SkippedReasons []string
	Parts          []BackupRunPart
}

var (
	errBackupTargetNotFound = notFoundf("backup target not found")
	errBackupTargetName     = conflictf("there is already a place for backups with that name; choose another name")
)

func backupTargetOf(r backupTargetRow) BackupTarget {
	return BackupTarget{ID: r.ID, Name: r.Name, Kind: r.Kind, Settings: r.Settings, Secret: r.Secret, RepositoryID: r.RepositoryID,
		Schedule: r.Schedule, KeepLast: r.KeepLast, KeepDaily: r.KeepDaily, KeepWeekly: r.KeepWeekly, KeepMonthly: r.KeepMonthly,
		DueFrom: r.DueFrom, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func backupRunOf(r backupRunRow) BackupRun {
	return BackupRun{ID: r.ID, TargetID: r.TargetID, Trigger: r.Trigger, Status: r.Status, StartedAt: r.StartedAt,
		FinishedAt: r.FinishedAt, SnapshotID: r.SnapshotID, Files: r.Files, Bytes: r.Bytes, NewBytes: r.NewBytes,
		Uploaded: r.Uploaded, Pruned: r.Pruned, Error: r.Error, Skipped: r.Skipped, SkippedPaths: r.SkippedPaths,
		SkippedReasons: r.SkippedReasons, Parts: r.Parts}
}

// MediaElsewhere counts the media whose content is not in the data
// directory but on a storage (they are not in backups).
func (s *Store) MediaElsewhere(ctx context.Context) (int64, error) {
	return s.r.media.Count(ctx, ablage.Ne("storage", ""))
}

// BackupTargets returns every backup target, sorted by name.
func (s *Store) BackupTargets(ctx context.Context) ([]BackupTarget, error) {
	rows, err := s.r.backupTargets.Find(ctx, ablage.Query{OrderBy: []ablage.Order{ablage.Asc("name"), ablage.Asc("id")}})
	if err != nil {
		return nil, err
	}
	out := make([]BackupTarget, 0, len(rows))
	for _, r := range rows {
		out = append(out, backupTargetOf(r))
	}
	return out, nil
}

// BackupTarget returns one backup target.
func (s *Store) BackupTarget(ctx context.Context, id string) (BackupTarget, error) {
	if id == "" {
		return BackupTarget{}, errBackupTargetNotFound
	}
	row, err := s.r.backupTargets.Get(ctx, id)
	if err != nil {
		return BackupTarget{}, missing(err, errBackupTargetNotFound)
	}
	return backupTargetOf(row), nil
}

// CountBackupTargets returns how many backup targets there are.
func (s *Store) CountBackupTargets(ctx context.Context) (int64, error) {
	return s.r.backupTargets.Count(ctx, ablage.All)
}

// AddBackupTarget stores a new backup target with the id t.ID (made
// before, since its sealed secret names it).
func (s *Store) AddBackupTarget(ctx context.Context, t BackupTarget) (BackupTarget, error) {
	if t.ID == "" || t.Name == "" || t.Kind == "" || t.RepositoryID == "" {
		return BackupTarget{}, invalidf("a backup target needs an id, a name, a kind and the id it was set up with")
	}
	now := s.now()
	row := backupTargetRow{ID: t.ID, Name: t.Name, Kind: t.Kind, Settings: t.Settings, Secret: t.Secret, RepositoryID: t.RepositoryID,
		Schedule: t.Schedule, KeepLast: t.KeepLast, KeepDaily: t.KeepDaily, KeepWeekly: t.KeepWeekly, KeepMonthly: t.KeepMonthly,
		DueFrom: secondsPtr(t.DueFrom), CreatedBy: t.CreatedBy, CreatedAt: now, UpdatedAt: now}
	if err := s.r.backupTargets.Create(ctx, &row); err != nil {
		return BackupTarget{}, dup(err, errBackupTargetName)
	}
	return backupTargetOf(row), nil
}

// UpdateBackupTarget lets fn change a stored target and saves it. The id,
// the repository id, who created it and when cannot change.
func (s *Store) UpdateBackupTarget(ctx context.Context, id string, fn func(*BackupTarget) error) (BackupTarget, error) {
	row, err := s.r.backupTargets.Update(ctx, id, func(row *backupTargetRow) error {
		t := backupTargetOf(*row)
		if err := fn(&t); err != nil {
			return err
		}
		if t.Name == "" || t.Kind == "" {
			return invalidf("a backup target needs a name and a kind")
		}
		row.Name, row.Kind, row.Settings, row.Secret = t.Name, t.Kind, t.Settings, t.Secret
		row.Schedule, row.KeepLast, row.KeepDaily, row.KeepWeekly, row.KeepMonthly = t.Schedule, t.KeepLast, t.KeepDaily, t.KeepWeekly, t.KeepMonthly
		row.DueFrom = secondsPtr(t.DueFrom)
		row.UpdatedAt = s.now()
		return nil
	})
	if err != nil {
		return BackupTarget{}, dup(missing(err, errBackupTargetNotFound), errBackupTargetName)
	}
	return backupTargetOf(row), nil
}

// DeleteBackupTarget removes a target and its runs (not the backups on it).
func (s *Store) DeleteBackupTarget(ctx context.Context, id string) error {
	return missing(s.r.backupTargets.Delete(ctx, id), errBackupTargetNotFound)
}

// AddBackupRun records a run, once: added is false when a run with the id
// is known already or its target is gone. It keeps the newest keep runs of
// the target and removes older ones.
func (s *Store) AddBackupRun(ctx context.Context, run BackupRun, keep int) (added bool, err error) {
	if run.ID == "" || run.TargetID == "" || (run.Status != BackupSucceeded && run.Status != BackupFailed) {
		return false, invalidf("a backup run needs an id, a target and a result")
	}
	keep = max(keep, 1)
	row := backupRunRow{ID: run.ID, TargetID: run.TargetID, Trigger: run.Trigger, Status: run.Status,
		StartedAt: seconds(run.StartedAt), FinishedAt: seconds(run.FinishedAt), SnapshotID: run.SnapshotID,
		Files: run.Files, Bytes: run.Bytes, NewBytes: run.NewBytes, Uploaded: run.Uploaded, Pruned: run.Pruned, Error: run.Error,
		Skipped: run.Skipped, SkippedPaths: run.SkippedPaths, SkippedReasons: run.SkippedReasons, Parts: run.Parts}
	err = s.tx(ctx, func(r repos) error {
		if ok, err := r.backupRuns.Exists(ctx, run.ID); err != nil || ok {
			return err
		}
		if ok, err := r.backupTargets.Exists(ctx, run.TargetID); err != nil || !ok {
			return err
		}
		if err := r.backupRuns.Create(ctx, &row); err != nil {
			return err
		}
		added = true
		old, err := r.backupRuns.Find(ctx, ablage.Query{Where: ablage.Eq("target_id", run.TargetID),
			OrderBy: []ablage.Order{ablage.Desc("finished_at"), ablage.Desc("id")}, Offset: keep})
		if err != nil {
			return err
		}
		for _, o := range old {
			if err := r.backupRuns.Delete(ctx, o.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return added, nil
}

// BackupRuns returns the runs of a target, newest first, at most limit.
func (s *Store) BackupRuns(ctx context.Context, targetID string, limit int) ([]BackupRun, error) {
	rows, err := s.r.backupRuns.Find(ctx, ablage.Query{Where: ablage.Eq("target_id", targetID),
		OrderBy: []ablage.Order{ablage.Desc("finished_at"), ablage.Desc("id")}, Limit: limit})
	if err != nil {
		return nil, err
	}
	out := make([]BackupRun, 0, len(rows))
	for _, r := range rows {
		out = append(out, backupRunOf(r))
	}
	return out, nil
}

// LastBackupRuns returns for each of the targets its newest run and its
// newest successful run (nil where there is none).
func (s *Store) LastBackupRuns(ctx context.Context, targetIDs []string) (last, lastOK map[string]*BackupRun, err error) {
	last, lastOK = map[string]*BackupRun{}, map[string]*BackupRun{}
	for _, id := range targetIDs {
		rows, err := s.r.backupRuns.Find(ctx, ablage.Query{Where: ablage.Eq("target_id", id),
			OrderBy: []ablage.Order{ablage.Desc("finished_at"), ablage.Desc("id")}, Limit: 1})
		if err != nil {
			return nil, nil, err
		}
		if len(rows) == 0 {
			continue
		}
		run := backupRunOf(rows[0])
		last[id] = &run
		if run.Status == BackupSucceeded {
			lastOK[id] = &run
			continue
		}
		ok, err := s.r.backupRuns.Find(ctx, ablage.Query{
			Where:   ablage.And(ablage.Eq("target_id", id), ablage.Eq("status", BackupSucceeded)),
			OrderBy: []ablage.Order{ablage.Desc("finished_at"), ablage.Desc("id")}, Limit: 1})
		if err != nil {
			return nil, nil, err
		}
		if len(ok) > 0 {
			run := backupRunOf(ok[0])
			lastOK[id] = &run
		}
	}
	return last, lastOK, nil
}

// BackupKey returns the sealed recovery key and whether an admin confirmed
// that it is kept safe; ErrNotFound if there is none yet.
func (s *Store) BackupKey(ctx context.Context) (sealed string, confirmed bool, err error) {
	row, err := s.r.backupKeys.Get(ctx, backupKeyID)
	if err != nil {
		return "", false, missing(err, notFoundf("no recovery key yet"))
	}
	return row.Sealed, row.Confirmed, nil
}

// PutBackupKey stores the sealed recovery key, unless there is one: then
// it answers ErrConflict, and the stored key stays.
func (s *Store) PutBackupKey(ctx context.Context, sealed string) error {
	row := backupKeyRow{ID: backupKeyID, Sealed: sealed, CreatedAt: s.now()}
	err := s.r.backupKeys.Create(ctx, &row)
	if errors.Is(err, ablage.ErrDuplicate) {
		return conflictf("there is a recovery key already")
	}
	return err
}

// ConfirmBackupKey remembers that an admin keeps the recovery key safe: it
// is not handed out again.
func (s *Store) ConfirmBackupKey(ctx context.Context) error {
	return missing(s.r.backupKeys.Patch(ctx, backupKeyID, ablage.Row{"confirmed": true}), notFoundf("no recovery key yet"))
}
