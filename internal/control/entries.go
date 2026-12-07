package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ownlabs-dev/owncms/internal/schema"
	"github.com/ownlabs-dev/owncms/internal/store"
)

// Entries are the content of a site: values of a content type's fields,
// per language where a field is translatable. The draft and the published
// version are kept apart, so a published entry can be worked on without
// changing what visitors read. Admins and editors who see the site write,
// publish and delete entries; read-only tokens only read. Deleted entries
// go to a bin for binDays and can be restored until then.

const (
	// binDays is how long deleted entries stay in the bin.
	binDays = 30
	// binCleanupEvery is how often the bin is emptied of older entries.
	binCleanupEvery = 6 * time.Hour
	maxReasonLen    = 500
	// maxEntriesPage bounds one page of a list of entries.
	maxEntriesPage = 200
)

var slugRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,98}[a-z0-9])?$`)

// Entry states (Entry.Status).
const (
	StatusDraft     = "draft"     // never published, or unpublished
	StatusPublished = "published" // published, the draft has no other changes
	StatusChanged   = "changed"   // published, the draft has changes not published yet
	StatusArchived  = "archived"
	StatusDeleted   = "deleted" // in the bin
)

// Entry is what callers see of an entry. Values is the draft; Published the
// values visitors read, nil while it is not published.
type Entry struct {
	ID          string         `json:"id"`
	Site        string         `json:"site"`
	Type        string         `json:"type"`
	Slug        string         `json:"slug"`
	Title       string         `json:"title"`
	Status      string         `json:"status"`
	Values      map[string]any `json:"values"`
	Published   map[string]any `json:"published"`
	Version     int64          `json:"version"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	PublishedAt *time.Time     `json:"published_at"`
	CreatedBy   string         `json:"created_by"`
	UpdatedBy   string         `json:"updated_by"`
	DeletedAt   *time.Time     `json:"deleted_at,omitempty"`
}

// NewEntry is an entry to add. Slug empty is made from its title. Values
// holds a value per field (an object per language for translatable
// fields). Publish publishes it right away. Reason says why, for the
// activity log and, later, the revision.
type NewEntry struct {
	Slug    string
	Values  map[string]any
	Publish bool
	Reason  string
}

// EntryChange changes an entry's draft. Values are merged into it: a field
// given replaces that field, null removes it; for a translatable field,
// the languages given replace those languages and null removes one.
// Replace replaces all values instead. Version is the version the change
// was made on (0: whatever is current).
type EntryChange struct {
	Version int64
	Slug    *string
	Values  map[string]any
	Replace bool
	Reason  string
}

// EntryList is one page of entries and how many there are in all.
type EntryList struct {
	Entries []Entry `json:"entries"`
	Total   int64   `json:"total"`
}

// EntryQuery selects the entries of a content type. Status is "" (all
// that are not archived or deleted), "published", "archived" or
// "deleted" (the bin).
type EntryQuery struct {
	Status string
	Limit  int
	Offset int
}

var errEntryNotFound = errorf(NotFound, "entry not found")

// entryRefNotFound answers a reference without "/" that is no entry's id.
// AI programs often give a bare slug, so it says how to name an entry.
func entryRefNotFound(ref string) *Error {
	const how = `name an entry by its id or as "<type>/<slug>" (such as "post/composting")`
	if ref == "" || len(ref) > 200 {
		return errorf(NotFound, "entry not found: %s", how)
	}
	return errorf(NotFound, "no entry has the id %q: %s", ref, how)
}

// needWriter: changing content, which admins and editors do, but not with
// a read-only token.
func needWriter(a Actor) error {
	if err := needAuth(a); err != nil {
		return err
	}
	if a.ReadOnly {
		return errReadOnly
	}
	return nil
}

func decodeValues(raw string) map[string]any {
	if raw == "" {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		slog.Error("stored values of an entry are not JSON", "err", err)
		return map[string]any{}
	}
	return m
}

func encodeValues(m map[string]any) (string, error) {
	if m == nil {
		m = map[string]any{}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "", newError(Internal, err)
	}
	return string(b), nil
}

func (s *Service) entryView(site store.Site, t ContentType, e store.Entry) Entry {
	draft := decodeValues(e.Draft)
	if draft == nil {
		draft = map[string]any{}
	}
	published := decodeValues(e.Published)
	status := StatusDraft
	switch {
	case e.DeletedAt != nil:
		status = StatusDeleted
	case e.Archived:
		status = StatusArchived
	case e.Published != "" && e.Published == e.Draft:
		status = StatusPublished
	case e.Published != "":
		status = StatusChanged
	}
	return Entry{ID: e.ID, Site: site.Key, Type: t.Key, Slug: e.Slug, Title: t.Schema.Title(draft, append([]string{site.DefaultLanguage}, site.Languages...)...),
		Status: status, Values: draft, Published: published, Version: e.Version, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
		PublishedAt: e.PublishedAt, CreatedBy: e.CreatedBy, UpdatedBy: e.UpdatedBy, DeletedAt: e.DeletedAt}
}

func check(site store.Site, complete bool) schema.Check {
	return schema.Check{Languages: site.Languages, Default: site.DefaultLanguage, Complete: complete}
}

// valuesError turns the problems found in values into an Invalid error.
func valuesError(err error) error {
	return errorf(Invalid, "%s", err.Error())
}

func validReason(v string) (string, error) {
	v = strings.Join(strings.Fields(v), " ")
	if utf8.RuneCountInString(v) > maxReasonLen {
		return "", errorf(Invalid, "the reason can have at most %d characters", maxReasonLen)
	}
	return v, nil
}

// checkRefs checks that the references in values point to entries of the
// site (not in the bin) of the content types the field allows, and that
// its media are media of the site.
func (s *Service) checkRefs(ctx context.Context, site store.Site, sc schema.Schema, values map[string]any) error {
	if err := s.checkMedia(ctx, site, sc, values); err != nil {
		return err
	}
	refs := sc.References(values)
	if len(refs) == 0 {
		return nil
	}
	ids := []string{}
	for _, r := range refs {
		if !slices.Contains(ids, r.ID) {
			ids = append(ids, r.ID)
		}
	}
	found, err := s.store.EntriesByID(ctx, site.ID, ids)
	if err != nil {
		return storeError(err)
	}
	types, err := s.store.ContentTypes(ctx, site.ID)
	if err != nil {
		return storeError(err)
	}
	typeKey := map[string]string{}
	for _, t := range types {
		typeKey[t.ID] = t.Key
	}
	var p schema.Problems
	for _, r := range refs {
		i := slices.IndexFunc(found, func(e store.Entry) bool { return e.ID == r.ID })
		switch {
		case i < 0:
			p = append(p, fmt.Sprintf("%s: there is no entry %q on this site", r.Where, r.ID))
		case len(r.Types) > 0 && !slices.Contains(r.Types, typeKey[found[i].TypeID]):
			p = append(p, fmt.Sprintf("%s: entry %q is a %s, the field takes %s", r.Where, r.ID, typeKey[found[i].TypeID], strings.Join(r.Types, ", ")))
		}
	}
	if len(p) > 0 {
		return valuesError(p)
	}
	return nil
}

// Entries lists entries of a content type, the most recently changed
// first.
func (s *Service) Entries(ctx context.Context, a Actor, siteRef, typeKey string, q EntryQuery) (EntryList, error) {
	site, st, err := s.contentType(ctx, a, siteRef, typeKey)
	if err != nil {
		return EntryList{}, err
	}
	t, err := typeView(site, st)
	if err != nil {
		return EntryList{}, err
	}
	f := store.EntryFilter{TypeID: st.ID, Limit: q.Limit, Offset: max(q.Offset, 0)}
	switch q.Status {
	case "":
	case StatusPublished:
		f.Published = true
	case StatusArchived:
		f.Archived = true
	case StatusDeleted:
		f.Deleted = true
	default:
		return EntryList{}, errorf(Invalid, "the status to list must be empty, %q, %q or %q", StatusPublished, StatusArchived, StatusDeleted)
	}
	if f.Limit <= 0 || f.Limit > maxEntriesPage {
		f.Limit = 50
	}
	list, total, err := s.store.Entries(ctx, f)
	if err != nil {
		return EntryList{}, storeError(err)
	}
	out := EntryList{Entries: make([]Entry, len(list)), Total: total}
	for i, e := range list {
		out.Entries[i] = s.entryView(site, t, e)
	}
	return out, nil
}

// entry finds an entry of a site by id, or by "<type>/<slug>".
func (s *Service) entry(ctx context.Context, a Actor, siteRef, ref string) (store.Site, ContentType, store.Entry, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return store.Site{}, ContentType{}, store.Entry{}, err
	}
	var e store.Entry
	if typ, slug, ok := strings.Cut(ref, "/"); ok {
		st, err := s.store.ContentType(ctx, site.ID, typ)
		if err == nil {
			e, err = s.store.EntryBySlug(ctx, st.ID, slug)
		}
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return store.Site{}, ContentType{}, store.Entry{}, errEntryNotFound
			}
			return store.Site{}, ContentType{}, store.Entry{}, storeError(err)
		}
	} else {
		e, err = s.store.Entry(ctx, site.ID, ref)
		if errors.Is(err, store.ErrNotFound) {
			return store.Site{}, ContentType{}, store.Entry{}, entryRefNotFound(ref)
		}
		if err != nil {
			return store.Site{}, ContentType{}, store.Entry{}, storeError(err)
		}
	}
	st, err := s.store.ContentTypeByID(ctx, site.ID, e.TypeID)
	if err != nil {
		return store.Site{}, ContentType{}, store.Entry{}, storeError(err)
	}
	t, err := typeView(site, st)
	if err != nil {
		return store.Site{}, ContentType{}, store.Entry{}, err
	}
	return site, t, e, nil
}

// Entry returns an entry of a site by id or "<type>/<slug>".
func (s *Service) Entry(ctx context.Context, a Actor, siteRef, ref string) (Entry, error) {
	site, t, e, err := s.entry(ctx, a, siteRef, ref)
	if err != nil {
		return Entry{}, err
	}
	return s.entryView(site, t, e), nil
}

// slugFrom makes a slug from an entry's title: lowercase letters, digits
// and hyphens, "entry" if nothing is left.
func slugFrom(title string) string {
	k := keyFromName(title)
	if k == "site" && !strings.Contains(strings.ToLower(title), "site") {
		k = "entry"
	}
	return k
}

func validSlug(v string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(v))
	if !slugRe.MatchString(s) {
		return "", errorf(Invalid, "the short name %q is not valid: use 1 to 100 lowercase letters, digits and hyphens, not starting or ending with a hyphen", strings.TrimSpace(v))
	}
	return s, nil
}

// CreateEntry adds an entry of a content type, as a draft or published
// right away.
func (s *Service) CreateEntry(ctx context.Context, a Actor, siteRef, typeKey string, n NewEntry) (Entry, error) {
	site, st, err := s.contentType(ctx, a, siteRef, typeKey)
	if err != nil {
		return Entry{}, err
	}
	if err := needWriter(a); err != nil {
		return Entry{}, err
	}
	t, err := typeView(site, st)
	if err != nil {
		return Entry{}, err
	}
	reason, err := validReason(n.Reason)
	if err != nil {
		return Entry{}, err
	}
	values, err := t.Schema.Values(n.Values, check(site, n.Publish))
	if err != nil {
		return Entry{}, valuesError(err)
	}
	if err := s.checkRefs(ctx, site, t.Schema, values); err != nil {
		return Entry{}, err
	}
	raw, err := encodeValues(values)
	if err != nil {
		return Entry{}, err
	}
	e := store.Entry{SiteID: site.ID, TypeID: st.ID, Draft: raw, CreatedBy: a.label(), UpdatedBy: a.label()}
	if n.Publish {
		e.Published = raw
	}
	auto := strings.TrimSpace(n.Slug) == ""
	if auto {
		e.Slug = slugFrom(t.Schema.Title(values, append([]string{site.DefaultLanguage}, site.Languages...)...))
	} else if e.Slug, err = validSlug(n.Slug); err != nil {
		return Entry{}, err
	}
	action := "entry.create"
	if n.Publish {
		action = "entry.create-publish"
	}
	base := e.Slug
	e = withSearch(site, t.Schema, e)
	var created store.Entry
	for i := 2; ; i++ {
		c := change(a, site, action, reason)
		if n.Publish {
			c.Event = s.entryEvent(site, t, EventPublish)
		}
		created, err = s.store.CreateEntry(ctx, e, c)
		if err == nil || !auto || !errors.Is(err, store.ErrConflict) || i > 50 {
			break
		}
		// A slug made from the title may be taken: number it.
		suffix := fmt.Sprintf("-%d", i)
		e.Slug = strings.TrimRight(base[:min(len(base), 100-len(suffix))], "-") + suffix
	}
	if err != nil {
		return Entry{}, storeError(err)
	}
	if n.Publish {
		s.wakeHooks()
	}
	v := s.entryView(site, t, created)
	s.record(ctx, a, action, entryLabel(site, t, v), reason)
	return v, nil
}

// entryEvents are the events for webhooks of the changes of an entry's
// state (setEntry); unarchiving leaves a draft and tells nobody.
var entryEvents = map[string]string{"entry.publish": EventPublish, "entry.unpublish": EventUnpublish, "entry.archive": EventArchive}

// change is what a change of an entry leaves as its revision.
func change(a Actor, site store.Site, action, reason string) store.Change {
	return store.Change{Action: strings.TrimPrefix(action, "entry."), Reason: reason, By: a.label(), Keep: site.KeepRevisions}
}

func entryLabel(site store.Site, t ContentType, e Entry) string {
	name := e.Title
	if name == "" {
		name = e.Slug
	}
	return site.Name + " / " + t.Name + " / " + name
}

// merge applies a change's values to the current ones (see EntryChange).
func merge(sc schema.Schema, cur, patch map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range cur {
		out[k] = v
	}
	for k, v := range patch {
		f, ok := sc.Field(k)
		pm, isMap := v.(map[string]any)
		if !ok || !f.Translatable || !isMap {
			if v == nil {
				delete(out, k)
			} else {
				out[k] = v
			}
			continue
		}
		langs := map[string]any{}
		if cm, ok := out[k].(map[string]any); ok {
			for l, lv := range cm {
				langs[l] = lv
			}
		}
		for l, lv := range pm {
			if lv == nil {
				delete(langs, l)
			} else {
				langs[l] = lv
			}
		}
		out[k] = langs
	}
	return out
}

// UpdateEntry changes an entry's draft (and slug). What visitors read
// changes only when it is published.
func (s *Service) UpdateEntry(ctx context.Context, a Actor, siteRef, ref string, c EntryChange) (Entry, error) {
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
	reason, err := validReason(c.Reason)
	if err != nil {
		return Entry{}, err
	}
	if c.Version != 0 {
		e.Version = c.Version
	}
	if c.Slug != nil {
		if e.Slug, err = validSlug(*c.Slug); err != nil {
			return Entry{}, err
		}
	}
	if c.Values != nil || c.Replace {
		// Values left over from an earlier schema or a language the site
		// no longer has are dropped before merging.
		cur, _ := t.Schema.Prune(decodeValues(e.Draft), check(site, false))
		next := c.Values
		if !c.Replace {
			next = merge(t.Schema, cur, c.Values)
		}
		values, err := t.Schema.Values(next, check(site, false))
		if err != nil {
			return Entry{}, valuesError(err)
		}
		if err := s.checkRefs(ctx, site, t.Schema, values); err != nil {
			return Entry{}, err
		}
		if e.Draft, err = encodeValues(values); err != nil {
			return Entry{}, err
		}
	}
	e.UpdatedBy = a.label()
	saved, err := s.store.UpdateEntry(ctx, withSearch(site, t.Schema, e), change(a, site, "entry.update", reason))
	if err != nil {
		return Entry{}, storeError(err)
	}
	v := s.entryView(site, t, saved)
	s.record(ctx, a, "entry.update", entryLabel(site, t, v), reason)
	return v, nil
}

// setEntry is a change of an entry's state (publish, archive, …): fn
// changes e and returns the action for the activity log.
func (s *Service) setEntry(ctx context.Context, a Actor, siteRef, ref string, version int64, reason string,
	fn func(site store.Site, t ContentType, e *store.Entry) (string, error)) (Entry, error) {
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
	if reason, err = validReason(reason); err != nil {
		return Entry{}, err
	}
	if version != 0 {
		e.Version = version
	}
	action, err := fn(site, t, &e)
	if err != nil {
		return Entry{}, err
	}
	e.UpdatedBy = a.label()
	c := change(a, site, action, reason)
	if ev, ok := entryEvents[action]; ok {
		c.Event = s.entryEvent(site, t, ev)
	}
	saved, err := s.store.UpdateEntry(ctx, withSearch(site, t.Schema, e), c)
	if err != nil {
		return Entry{}, storeError(err)
	}
	if c.Event != nil {
		s.wakeHooks()
	}
	v := s.entryView(site, t, saved)
	s.record(ctx, a, action, entryLabel(site, t, v), reason)
	return v, nil
}

// PublishEntry publishes an entry's draft: what visitors read becomes the
// draft. Required fields must have a value (in the default language).
func (s *Service) PublishEntry(ctx context.Context, a Actor, siteRef, ref string, version int64, reason string) (Entry, error) {
	return s.setEntry(ctx, a, siteRef, ref, version, reason, func(site store.Site, t ContentType, e *store.Entry) (string, error) {
		cur, dropped := t.Schema.Prune(decodeValues(e.Draft), check(site, false))
		if len(dropped) > 0 {
			return "", errorf(Invalid, "the draft has values that no longer fit (%s); save the entry first", strings.Join(dropped, ", "))
		}
		values, err := t.Schema.Values(cur, check(site, true))
		if err != nil {
			return "", valuesError(err)
		}
		if err := s.checkRefs(ctx, site, t.Schema, values); err != nil {
			return "", err
		}
		raw, err := encodeValues(values)
		if err != nil {
			return "", err
		}
		e.Draft, e.Published, e.Archived = raw, raw, false
		now := s.now()
		e.PublishedAt = &now
		return "entry.publish", nil
	})
}

// UnpublishEntry takes an entry away from visitors; its draft stays.
func (s *Service) UnpublishEntry(ctx context.Context, a Actor, siteRef, ref string, version int64, reason string) (Entry, error) {
	return s.setEntry(ctx, a, siteRef, ref, version, reason, func(_ store.Site, _ ContentType, e *store.Entry) (string, error) {
		if e.Published == "" {
			return "", errorf(Conflict, "the entry is not published")
		}
		e.Published = ""
		return "entry.unpublish", nil
	})
}

// ArchiveEntry puts an entry away (archived true): it is unpublished and
// left out of lists, but kept. Archived false brings it back as a draft.
func (s *Service) ArchiveEntry(ctx context.Context, a Actor, siteRef, ref string, archived bool, version int64, reason string) (Entry, error) {
	return s.setEntry(ctx, a, siteRef, ref, version, reason, func(_ store.Site, _ ContentType, e *store.Entry) (string, error) {
		if e.Archived == archived {
			return "", errorf(Conflict, "the entry is %s already", map[bool]string{true: "archived", false: "not archived"}[archived])
		}
		e.Archived = archived
		if archived {
			e.Published = ""
			return "entry.archive", nil
		}
		return "entry.unarchive", nil
	})
}

// DeleteEntry moves an entry to the bin, where it stays for binDays.
func (s *Service) DeleteEntry(ctx context.Context, a Actor, siteRef, ref, reason string) error {
	site, t, e, err := s.entry(ctx, a, siteRef, ref)
	if err != nil {
		return err
	}
	if err := needWriter(a); err != nil {
		return err
	}
	if e.DeletedAt != nil {
		return errorf(Conflict, "the entry is in the bin already")
	}
	if reason, err = validReason(reason); err != nil {
		return err
	}
	c := change(a, site, "entry.delete", reason)
	c.Event = s.entryEvent(site, t, EventDelete)
	if err := s.store.DeleteEntry(ctx, e.ID, c); err != nil {
		return storeError(err)
	}
	s.wakeHooks()
	s.record(ctx, a, "entry.delete", entryLabel(site, t, s.entryView(site, t, e)), reason)
	return nil
}

// RestoreEntry takes an entry out of the bin, as it was.
func (s *Service) RestoreEntry(ctx context.Context, a Actor, siteRef, id string) (Entry, error) {
	site, t, e, err := s.entry(ctx, a, siteRef, id)
	if err != nil {
		return Entry{}, err
	}
	if err := needWriter(a); err != nil {
		return Entry{}, err
	}
	if e.DeletedAt == nil {
		return Entry{}, errorf(Conflict, "the entry is not in the bin")
	}
	c := change(a, site, "entry.restore", "")
	c.Event = s.entryEvent(site, t, EventRestore)
	if err := s.store.RestoreEntry(ctx, withSearch(site, t.Schema, e), c); err != nil {
		return Entry{}, storeError(err)
	}
	s.wakeHooks()
	restored, err := s.store.Entry(ctx, site.ID, e.ID)
	if err != nil {
		return Entry{}, storeError(err)
	}
	v := s.entryView(site, t, restored)
	s.record(ctx, a, "entry.restore", entryLabel(site, t, v), "")
	return v, nil
}

// runBinCleanup removes entries that are in the bin for longer than
// binDays now and then.
func (s *Service) runBinCleanup(ctx context.Context) {
	for {
		n, err := s.store.PurgeEntries(ctx, s.now().Add(-binDays*24*time.Hour))
		if err != nil && ctx.Err() == nil {
			slog.Warn("could not empty the bin", "err", err)
		} else if n > 0 {
			slog.Info("removed entries from the bin for good", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(binCleanupEvery):
		}
	}
}
