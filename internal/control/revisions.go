package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/ownlabs-dev/owncms/internal/diff"
	"github.com/ownlabs-dev/owncms/internal/schema"
	"github.com/ownlabs-dev/owncms/internal/store"
)

// Every change of an entry leaves a revision with its complete state
// (store.addRevision, in the same transaction): what was done, by whom,
// why. Revisions are read by everyone who sees the entry; going back to
// one (RevertEntry) is a change like any other and leaves a revision of its
// own, so nothing is lost. A site can keep only the newest revisions of
// each entry (Site.KeepRevisions).

// maxKeepRevisions is the highest number of revisions a site may keep per
// entry, short of all.
const maxKeepRevisions = 10_000

// Revision is what callers see of a revision. Values and Published are
// only filled when one revision is asked for.
type Revision struct {
	Number    int64          `json:"number"`
	Action    string         `json:"action"`
	Reason    string         `json:"reason"`
	By        string         `json:"by"`
	At        time.Time      `json:"at"`
	Slug      string         `json:"slug"`
	Status    string         `json:"status"`
	Values    map[string]any `json:"values,omitempty"`
	Published map[string]any `json:"published,omitempty"`
}

// RevisionList is one page of revisions, the newest first.
type RevisionList struct {
	Revisions []Revision `json:"revisions"`
	Total     int64      `json:"total"`
}

// Diff is what changed from one revision of an entry to another.
type Diff struct {
	From   int64       `json:"from"`
	To     int64       `json:"to"`
	Slug   []string    `json:"slug,omitempty"`   // [before, after] when it changed
	Status []string    `json:"status,omitempty"` // [before, after] when it changed
	Fields []FieldDiff `json:"fields"`
}

// FieldDiff is one field (in one language, when translatable) that
// changed. Lines compare texts line by line.
type FieldDiff struct {
	Field    string      `json:"field"`
	Label    string      `json:"label"`
	Language string      `json:"language,omitempty"`
	Change   string      `json:"change"` // added, removed or changed
	Before   any         `json:"before,omitempty"`
	After    any         `json:"after,omitempty"`
	Lines    []diff.Line `json:"lines,omitempty"`
}

var errRevisionNotFound = errorf(NotFound, "revision not found")

func revisionStatus(r store.Revision) string {
	switch {
	case r.Action == "delete":
		return StatusDeleted
	case r.Archived:
		return StatusArchived
	case r.Published != "" && r.Published == r.Draft:
		return StatusPublished
	case r.Published != "":
		return StatusChanged
	}
	return StatusDraft
}

func revisionView(r store.Revision, full bool) Revision {
	v := Revision{Number: r.Number, Action: r.Action, Reason: r.Reason, By: r.By, At: r.At, Slug: r.Slug, Status: revisionStatus(r)}
	if full {
		v.Values = decodeValues(r.Draft)
		if v.Values == nil {
			v.Values = map[string]any{}
		}
		v.Published = decodeValues(r.Published)
	}
	return v
}

// Revisions lists the revisions of an entry, the newest first.
func (s *Service) Revisions(ctx context.Context, a Actor, siteRef, ref string, limit, offset int) (RevisionList, error) {
	_, _, e, err := s.entry(ctx, a, siteRef, ref)
	if err != nil {
		return RevisionList{}, err
	}
	if limit <= 0 || limit > maxEntriesPage {
		limit = 50
	}
	list, total, err := s.store.Revisions(ctx, e.ID, limit, max(offset, 0))
	if err != nil {
		return RevisionList{}, storeError(err)
	}
	out := RevisionList{Revisions: make([]Revision, len(list)), Total: total}
	for i, r := range list {
		out.Revisions[i] = revisionView(r, false)
	}
	return out, nil
}

// revision returns revision number of entry e; 0 means the newest.
func (s *Service) revision(ctx context.Context, e store.Entry, number int64) (store.Revision, error) {
	if number <= 0 {
		list, _, err := s.store.Revisions(ctx, e.ID, 1, 0)
		if err != nil {
			return store.Revision{}, storeError(err)
		}
		if len(list) == 0 {
			return store.Revision{}, errRevisionNotFound
		}
		return list[0], nil
	}
	r, err := s.store.Revision(ctx, e.ID, number)
	if errors.Is(err, store.ErrNotFound) {
		return store.Revision{}, errorf(NotFound, "the entry has no revision %d (any more)", number)
	}
	if err != nil {
		return store.Revision{}, storeError(err)
	}
	return r, nil
}

// Revision returns one revision of an entry with its values; number 0 is
// the newest.
func (s *Service) Revision(ctx context.Context, a Actor, siteRef, ref string, number int64) (Revision, error) {
	_, _, e, err := s.entry(ctx, a, siteRef, ref)
	if err != nil {
		return Revision{}, err
	}
	r, err := s.revision(ctx, e, number)
	if err != nil {
		return Revision{}, err
	}
	return revisionView(r, true), nil
}

// DiffRevisions compares two revisions of an entry field by field: from
// (0: the one before to) and to (0: the newest).
func (s *Service) DiffRevisions(ctx context.Context, a Actor, siteRef, ref string, from, to int64) (Diff, error) {
	_, t, e, err := s.entry(ctx, a, siteRef, ref)
	if err != nil {
		return Diff{}, err
	}
	rt, err := s.revision(ctx, e, to)
	if err != nil {
		return Diff{}, err
	}
	var rf store.Revision
	if from <= 0 {
		if rt.Number > 1 {
			rf, err = s.revision(ctx, e, rt.Number-1)
		} else {
			rf = store.Revision{Number: 0}
		}
	} else {
		rf, err = s.revision(ctx, e, from)
	}
	if err != nil {
		return Diff{}, err
	}
	d := Diff{From: rf.Number, To: rt.Number, Fields: compareValues(t.Schema, decodeValues(rf.Draft), decodeValues(rt.Draft))}
	if rf.Number > 0 && rf.Slug != rt.Slug {
		d.Slug = []string{rf.Slug, rt.Slug}
	}
	if rf.Number > 0 {
		if before, after := revisionStatus(rf), revisionStatus(rt); before != after {
			d.Status = []string{before, after}
		}
	}
	return d, nil
}

// compareValues lists the fields that differ between two sets of values,
// in the order of the schema, then fields the schema no longer has.
func compareValues(sc schema.Schema, a, b map[string]any) []FieldDiff {
	out := []FieldDiff{}
	keys := []string{}
	for _, f := range sc.Fields {
		keys = append(keys, f.Key)
	}
	for _, k := range slices.Sorted(maps.Keys(a)) {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(b)) {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	for _, k := range keys {
		f, known := sc.Field(k)
		label := k
		if known {
			label = f.Label
		}
		av, aok := a[k]
		bv, bok := b[k]
		if known && f.Translatable {
			am, _ := av.(map[string]any)
			bm, _ := bv.(map[string]any)
			langs := slices.Sorted(maps.Keys(am))
			for _, l := range slices.Sorted(maps.Keys(bm)) {
				if !slices.Contains(langs, l) {
					langs = append(langs, l)
				}
			}
			for _, l := range langs {
				x, xok := am[l]
				y, yok := bm[l]
				if d, ok := compareOne(f, x, xok, y, yok); ok {
					d.Field, d.Label, d.Language = k, label, l
					out = append(out, d)
				}
			}
			continue
		}
		if d, ok := compareOne(f, av, aok, bv, bok); ok {
			d.Field, d.Label = k, label
			out = append(out, d)
		}
	}
	return out
}

func compareOne(f schema.Field, a any, aok bool, b any, bok bool) (FieldDiff, bool) {
	switch {
	case !aok && !bok:
		return FieldDiff{}, false
	case !aok:
		d := FieldDiff{Change: "added", After: b}
		d.Lines = textLines(f, nil, b)
		return d, true
	case !bok:
		return FieldDiff{Change: "removed", Before: a}, true
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) == string(jb) {
		return FieldDiff{}, false
	}
	return FieldDiff{Change: "changed", Before: a, After: b, Lines: textLines(f, a, b)}, true
}

// textLines compares text and Markdown values line by line.
func textLines(f schema.Field, a, b any) []diff.Line {
	if f.Kind != schema.Text && f.Kind != schema.Markdown {
		return nil
	}
	as, _ := a.(string)
	bs, _ := b.(string)
	if !strings.Contains(as+bs, "\n") && f.Kind == schema.Text {
		return nil
	}
	return diff.Lines(as, bs)
}

// RevertEntry makes an earlier revision's values the entry's draft again,
// as a new revision; what visitors read changes only when it is published.
// Values that no longer fit the content type are left out and named in the
// answer's reason. The slug stays as it is.
func (s *Service) RevertEntry(ctx context.Context, a Actor, siteRef, ref string, number, version int64, reason string) (Entry, error) {
	site, t, e, err := s.entry(ctx, a, siteRef, ref)
	if err != nil {
		return Entry{}, err
	}
	if err := needWriter(a); err != nil {
		return Entry{}, err
	}
	if e.DeletedAt != nil {
		return Entry{}, errorf(Conflict, "the entry is in the bin; restore it first")
	}
	if number <= 0 {
		return Entry{}, errorf(Invalid, "say which revision to go back to")
	}
	r, err := s.revision(ctx, e, number)
	if err != nil {
		return Entry{}, err
	}
	if reason, err = validReason(reason); err != nil {
		return Entry{}, err
	}
	if reason == "" {
		reason = fmt.Sprintf("back to revision %d", number)
	}
	values, dropped := t.Schema.Prune(decodeValues(r.Draft), check(site, false))
	if len(dropped) > 0 {
		reason += fmt.Sprintf(" (left out, no longer fitting: %s)", strings.Join(dropped, ", "))
	}
	if err := s.checkRefs(ctx, site, t.Schema, values); err != nil {
		return Entry{}, err
	}
	if e.Draft, err = encodeValues(values); err != nil {
		return Entry{}, err
	}
	if version != 0 {
		e.Version = version
	}
	e.UpdatedBy = a.label()
	saved, err := s.store.UpdateEntry(ctx, withSearch(site, t.Schema, e), change(a, site, "entry.revert", reason))
	if err != nil {
		return Entry{}, storeError(err)
	}
	v := s.entryView(site, t, saved)
	s.record(ctx, a, "entry.revert", entryLabel(site, t, v), reason)
	return v, nil
}
