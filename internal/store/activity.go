package store

import (
	"context"
	"errors"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// The kinds of things an entry of the activity log can name by id. They are
// stored: never rename one.
const (
	TargetToken   = "token"
	TargetUser    = "user"
	TargetSite    = "site"
	TargetStorage = "storage"
)

// Activity is one entry of the activity log. TargetKind and TargetID name
// the thing Target is about, when it has a page to go to; both are empty
// for older entries.
type Activity struct {
	ID         string
	At         time.Time
	Actor      string
	Action     string
	Target     string
	Detail     string
	TargetKind string
	TargetID   string
}

// AddActivity appends an entry; At is set to now.
func (s *Store) AddActivity(ctx context.Context, a Activity) error {
	// The next number is the highest plus one. On SQLite transactions are
	// serialized (one connection), on Postgres two writers can pick the same
	// number: the unique index refuses the second, which tries again.
	var err error
	for range 5 {
		err = s.tx(ctx, func(r repos) error {
			res, err := r.activity.Aggregate(ctx, ablage.Aggregation{Values: []ablage.Agg{ablage.Max("seq", "last")}})
			if err != nil {
				return err
			}
			last, _ := res[0]["last"].(int64)
			return r.activity.Create(ctx, &activityRow{Seq: last + 1, At: s.now(), Actor: a.Actor, Action: a.Action, Target: a.Target, Detail: a.Detail,
				TargetKind: a.TargetKind, TargetID: a.TargetID})
		})
		if !errors.Is(err, ablage.ErrDuplicate) {
			return err
		}
	}
	return err
}

// Activities returns the newest entries first.
func (s *Store) Activities(ctx context.Context, limit int) ([]Activity, error) {
	list, err := s.r.activity.Find(ctx, ablage.Query{
		OrderBy: []ablage.Order{ablage.Desc("seq")},
		Limit:   max(limit, 0),
	})
	if err != nil {
		return nil, err
	}
	out := make([]Activity, len(list))
	for i, a := range list {
		out[i] = Activity{ID: a.ID, At: a.At, Actor: a.Actor, Action: a.Action, Target: a.Target, Detail: a.Detail,
			TargetKind: a.TargetKind, TargetID: a.TargetID}
	}
	return out, nil
}

// ExistingTargets returns which of the ids of things of the kind (users,
// sites and storages; see TargetUser…) still exist, in one query per kind.
// Access tokens are checked by their owner instead (Tokens).
func (s *Store) ExistingTargets(ctx context.Context, kind string, ids []string) (map[string]bool, error) {
	found := map[string]bool{}
	if len(ids) == 0 {
		return found, nil
	}
	var err error
	where := ablage.In("id", ids...)
	switch kind {
	case TargetUser:
		err = collectIDs(ctx, s.r.users, where, func(r userRow) string { return r.ID }, found)
	case TargetSite:
		err = collectIDs(ctx, s.r.sites, where, func(r siteRow) string { return r.ID }, found)
	case TargetStorage:
		err = collectIDs(ctx, s.r.storages, where, func(r storageRow) string { return r.ID }, found)
	}
	return found, err
}

func collectIDs[T any](ctx context.Context, repo *ablage.Repository[T], where ablage.Cond, id func(T) string, found map[string]bool) error {
	rows, err := repo.Find(ctx, ablage.Query{Where: where})
	if err != nil {
		return err
	}
	for _, r := range rows {
		found[id(r)] = true
	}
	return nil
}
