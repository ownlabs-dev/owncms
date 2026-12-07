package store

import (
	"context"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// Revision is the complete state of an entry after one change.
type Revision struct {
	ID        string
	EntryID   string
	Number    int64
	Action    string
	Reason    string
	By        string
	At        time.Time
	Slug      string
	Draft     string
	Published string
	Archived  bool
}

// Change says what a change of an entry was, for the revision it leaves:
// the action ("create", "update", "publish", …), why and by whom, and how
// many revisions of the entry to keep (0: all). Event, when set, is told
// to the site's webhooks in the same transaction.
type Change struct {
	Action string
	Reason string
	By     string
	Keep   int
	Event  *Event
}

var errRevisionNotFound = notFoundf("revision not found")

func revisionOf(r revisionRow) Revision {
	v := Revision{ID: r.ID, EntryID: r.EntryID, Number: r.Number, Action: r.Action, Reason: r.Reason, By: r.By, At: r.At,
		Slug: r.Slug, Draft: r.Draft, Archived: r.Archived}
	if r.Published != nil {
		v.Published = *r.Published
	}
	return v
}

// addRevision records the state of entry row after change c, inside the
// transaction of the change, and drops the oldest revisions beyond c.Keep.
func (s *Store) addRevision(ctx context.Context, r repos, row entryRow, c Change) error {
	res, err := r.revisions.Aggregate(ctx, ablage.Aggregation{Where: ablage.Eq("entry_id", row.ID), Values: []ablage.Agg{ablage.Max("number", "last")}})
	if err != nil {
		return err
	}
	var last int64
	if len(res) > 0 {
		last, _ = res[0]["last"].(int64)
	}
	rev := revisionRow{EntryID: row.ID, Number: last + 1, Action: c.Action, Reason: c.Reason, By: c.By, At: s.now(),
		Slug: row.Slug, Draft: row.Draft, Published: row.Published, Archived: row.Archived}
	if err := r.revisions.Create(ctx, &rev); err != nil {
		return err
	}
	if c.Keep > 0 && rev.Number > int64(c.Keep) {
		if _, err := r.revisions.DeleteWhere(ctx, ablage.And(ablage.Eq("entry_id", row.ID), ablage.Lte("number", rev.Number-int64(c.Keep)))); err != nil {
			return err
		}
	}
	if c.Event != nil {
		return s.addEvent(ctx, r, row, c.Event)
	}
	return nil
}

// Revisions lists the revisions of an entry, the newest first, and how
// many there are.
func (s *Store) Revisions(ctx context.Context, entryID string, limit, offset int) ([]Revision, int64, error) {
	where := ablage.Eq("entry_id", entryID)
	n, err := s.r.revisions.Count(ctx, where)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.r.revisions.Find(ctx, ablage.Query{Where: where, OrderBy: []ablage.Order{ablage.Desc("number")}, Limit: limit, Offset: offset})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Revision, len(rows))
	for i, r := range rows {
		out[i] = revisionOf(r)
	}
	return out, n, nil
}

// Revision returns revision number of an entry.
func (s *Store) Revision(ctx context.Context, entryID string, number int64) (Revision, error) {
	row, err := s.r.revisions.First(ctx, ablage.Query{Where: ablage.And(ablage.Eq("entry_id", entryID), ablage.Eq("number", number))})
	if err != nil {
		return Revision{}, missing(err, errRevisionNotFound)
	}
	return revisionOf(row), nil
}
