package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ownlabs-dev/owncms/internal/schema"
	"github.com/ownlabs-dev/owncms/internal/store"
)

// Content types belong to a site and are defined by its admins (and AI
// programs with an admin's token): a key, a name, a description and the
// schema of their fields (internal/schema). Everyone who sees the site
// reads them, editors too, since they write entries of them. The key
// never changes: AI programs' tools are named after it.

const (
	// maxContentTypes bounds the content types of one site.
	maxContentTypes = 200
	maxDescription  = 1000
)

var typeKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// ContentType is what callers see of a content type.
type ContentType struct {
	ID          string        `json:"id"`
	Site        string        `json:"site"`
	Key         string        `json:"key"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Schema      schema.Schema `json:"schema"`
	Version     int64         `json:"version"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
}

// NewContentType is a content type to add. Schema is the JSON of its
// fields and block types.
type NewContentType struct {
	Key         string
	Name        string
	Description string
	Schema      []byte
}

// ContentTypeChange changes a content type; nil fields stay as they are.
// Version is the version the change was made on (0: whatever is current).
// A new schema that would drop values of existing entries is refused with
// the code CodeAffectsEntries unless Confirm is set.
type ContentTypeChange struct {
	Version     int64
	Name        *string
	Description *string
	Schema      []byte
	Confirm     bool
}

// CodeAffectsEntries: a change of a content type's fields would remove
// values of existing entries; repeat it with confirm (Error.Code).
const CodeAffectsEntries = "affects_entries"

var errTypeNotFound = errorf(NotFound, "content type not found")

// typeView turns a stored content type into what callers see; its schema
// was checked when it was saved.
func typeView(site store.Site, t store.ContentType) (ContentType, error) {
	var sc schema.Schema
	if err := json.Unmarshal([]byte(t.Schema), &sc); err != nil {
		return ContentType{}, newError(Internal, fmt.Errorf("content type %s of site %s: %w", t.Key, site.Key, err))
	}
	return ContentType{ID: t.ID, Site: site.Key, Key: t.Key, Name: t.Name, Description: t.Description, Schema: sc,
		Version: t.Version, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}, nil
}

// ContentTypes lists the content types of a site the actor sees.
func (s *Service) ContentTypes(ctx context.Context, a Actor, siteRef string) ([]ContentType, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return nil, err
	}
	list, err := s.store.ContentTypes(ctx, site.ID)
	if err != nil {
		return nil, storeError(err)
	}
	out := make([]ContentType, 0, len(list))
	for _, t := range list {
		v, err := typeView(site, t)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// ContentType returns one content type of a site.
func (s *Service) ContentType(ctx context.Context, a Actor, siteRef, key string) (ContentType, error) {
	site, t, err := s.contentType(ctx, a, siteRef, key)
	if err != nil {
		return ContentType{}, err
	}
	return typeView(site, t)
}

// EntrySchema returns the JSON Schema of the values of an entry of the
// content type, for the site's languages: what an AI program may send.
func (s *Service) EntrySchema(ctx context.Context, a Actor, siteRef, key string) (map[string]any, error) {
	site, t, err := s.contentType(ctx, a, siteRef, key)
	if err != nil {
		return nil, err
	}
	v, err := typeView(site, t)
	if err != nil {
		return nil, err
	}
	return v.Schema.JSONSchema(site.Languages), nil
}

func (s *Service) contentType(ctx context.Context, a Actor, siteRef, key string) (store.Site, store.ContentType, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return store.Site{}, store.ContentType{}, err
	}
	t, err := s.store.ContentType(ctx, site.ID, strings.ToLower(strings.TrimSpace(key)))
	if errors.Is(err, store.ErrNotFound) {
		return store.Site{}, store.ContentType{}, errTypeNotFound
	}
	if err != nil {
		return store.Site{}, store.ContentType{}, storeError(err)
	}
	return site, t, nil
}

// checkSchema parses a schema and checks that the content types its
// reference fields name exist on the site (or are self, the type being
// saved). It returns the schema as it is stored.
func (s *Service) checkSchema(ctx context.Context, site store.Site, self string, raw []byte) (string, error) {
	sc, err := schema.Parse(raw)
	if err != nil {
		return "", errorf(Invalid, "%s", err.Error())
	}
	var refs []string
	for _, f := range sc.Fields {
		refs = append(refs, f.Types...)
	}
	for _, b := range sc.Blocks {
		for _, f := range b.Fields {
			refs = append(refs, f.Types...)
		}
	}
	if len(refs) > 0 {
		list, err := s.store.ContentTypes(ctx, site.ID)
		if err != nil {
			return "", storeError(err)
		}
		for _, r := range refs {
			if r != self && !slices.ContainsFunc(list, func(t store.ContentType) bool { return t.Key == r }) {
				return "", errorf(Invalid, "a reference field names the content type %q, which the site does not have", r)
			}
		}
	}
	b, err := json.Marshal(sc)
	if err != nil {
		return "", newError(Internal, err)
	}
	return string(b), nil
}

func validDescription(v string) (string, error) {
	v = strings.TrimSpace(v)
	if utf8.RuneCountInString(v) > maxDescription {
		return "", errorf(Invalid, "the description can have at most %d characters", maxDescription)
	}
	return v, nil
}

// CreateContentType adds a content type to a site. Admins who see the
// site may.
func (s *Service) CreateContentType(ctx context.Context, a Actor, siteRef string, n NewContentType) (ContentType, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return ContentType{}, err
	}
	if err := needAdmin(a); err != nil {
		return ContentType{}, err
	}
	key := strings.ToLower(strings.TrimSpace(n.Key))
	if !typeKeyRe.MatchString(key) {
		return ContentType{}, errorf(Invalid, "the key %q is not valid: start with a lowercase letter, then lowercase letters, digits and underscores (at most 63)", n.Key)
	}
	if key == "media" {
		return ContentType{}, errorf(Invalid, "the key \"media\" is taken by the site's images and files; choose another one")
	}
	if key == "search" {
		return ContentType{}, errorf(Invalid, "the key \"search\" is taken by the search of the site's content; choose another one")
	}
	name, err := shortName(n.Name, "content type")
	if err != nil {
		return ContentType{}, err
	}
	desc, err := validDescription(n.Description)
	if err != nil {
		return ContentType{}, err
	}
	existing, err := s.store.ContentTypes(ctx, site.ID)
	if err != nil {
		return ContentType{}, storeError(err)
	}
	if len(existing) >= maxContentTypes {
		return ContentType{}, errorf(Conflict, "a site can have at most %d content types", maxContentTypes)
	}
	sc, err := s.checkSchema(ctx, site, key, n.Schema)
	if err != nil {
		return ContentType{}, err
	}
	t, err := s.store.CreateContentType(ctx, store.ContentType{SiteID: site.ID, Key: key, Name: name, Description: desc, Schema: sc})
	if err != nil {
		return ContentType{}, storeError(err)
	}
	s.record(ctx, a, "type.create", site.Name+" / "+t.Name, "key "+t.Key)
	return typeView(site, t)
}

// UpdateContentType changes a content type's name, description or schema.
// Admins who see the site may. A new schema is checked against every entry
// of the type (also those in the bin, draft and published values): values
// that no longer fit would be removed, which needs Confirm.
func (s *Service) UpdateContentType(ctx context.Context, a Actor, siteRef, key string, c ContentTypeChange) (ContentType, error) {
	site, cur, err := s.contentType(ctx, a, siteRef, key)
	if err != nil {
		return ContentType{}, err
	}
	if err := needAdmin(a); err != nil {
		return ContentType{}, err
	}
	next := cur
	if c.Version != 0 {
		next.Version = c.Version
	}
	var changed []string
	if c.Name != nil {
		if next.Name, err = shortName(*c.Name, "content type"); err != nil {
			return ContentType{}, err
		}
		if next.Name != cur.Name {
			changed = append(changed, "name "+next.Name)
		}
	}
	if c.Description != nil {
		if next.Description, err = validDescription(*c.Description); err != nil {
			return ContentType{}, err
		}
		if next.Description != cur.Description {
			changed = append(changed, "description")
		}
	}
	if c.Schema != nil {
		if next.Schema, err = s.checkSchema(ctx, site, cur.Key, c.Schema); err != nil {
			return ContentType{}, err
		}
		if next.Schema != cur.Schema {
			changed = append(changed, "fields")
		}
	}
	var fitted []store.Entry
	if next.Schema != cur.Schema {
		var affected []string
		fitted, affected, err = s.fitEntries(ctx, site, next)
		if err != nil {
			return ContentType{}, err
		}
		if len(fitted) > 0 && !c.Confirm {
			return ContentType{}, &Error{Kind: Conflict, Code: CodeAffectsEntries, Msg: fmt.Sprintf(
				"this change removes values from %d %s (%s); repeat it with confirm to change them",
				len(fitted), plural(len(fitted), "entry", "entries"), strings.Join(affected, ", "))}
		}
		if len(fitted) > 0 {
			changed = append(changed, fmt.Sprintf("values removed from %d %s", len(fitted), plural(len(fitted), "entry", "entries")))
		}
	}
	var reindex []store.Entry
	if next.Schema != cur.Schema {
		// The new fields decide what entries are found by.
		nt, err := typeView(site, next)
		if err != nil {
			return ContentType{}, err
		}
		all, err := s.store.AllEntries(ctx, next.ID)
		if err != nil {
			return ContentType{}, storeError(err)
		}
		for i := range fitted {
			fitted[i] = withSearch(site, nt.Schema, fitted[i])
		}
		for _, e := range all {
			if e.DeletedAt == nil && !e.Archived && !slices.ContainsFunc(fitted, func(f store.Entry) bool { return f.ID == e.ID }) {
				reindex = append(reindex, withSearch(site, nt.Schema, e))
			}
		}
	}
	t, err := s.store.UpdateContentTypeAndEntries(ctx, next, fitted, reindex,
		change(a, site, "fit", fmt.Sprintf("the fields of %s changed", next.Name)))
	if err != nil {
		return ContentType{}, storeError(err)
	}
	if len(changed) > 0 {
		s.record(ctx, a, "type.update", site.Name+" / "+t.Name, strings.Join(changed, ", "))
	}
	return typeView(site, t)
}

// fitEntries fits the values of every entry of a content type to its new
// schema: it returns the entries that change, with their values pruned,
// and what is removed (at most a few, for the message).
func (s *Service) fitEntries(ctx context.Context, site store.Site, t store.ContentType) ([]store.Entry, []string, error) {
	var sc schema.Schema
	if err := json.Unmarshal([]byte(t.Schema), &sc); err != nil {
		return nil, nil, newError(Internal, err)
	}
	list, err := s.store.AllEntries(ctx, t.ID)
	if err != nil {
		return nil, nil, storeError(err)
	}
	var out []store.Entry
	var what []string
	c := check(site, false)
	for _, e := range list {
		changed := false
		for _, raw := range []*string{&e.Draft, &e.Published} {
			if *raw == "" {
				continue
			}
			kept, dropped := sc.Prune(decodeValues(*raw), c)
			if len(dropped) == 0 {
				continue
			}
			changed = true
			for _, d := range dropped {
				if !slices.Contains(what, d) && len(what) < 5 {
					what = append(what, d)
				}
			}
			if *raw, err = encodeValues(kept); err != nil {
				return nil, nil, err
			}
		}
		if changed {
			out = append(out, e)
		}
	}
	return out, what, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// DeleteContentType removes a content type with all its entries; confirm
// repeats its name or key. Admins who see the site may.
func (s *Service) DeleteContentType(ctx context.Context, a Actor, siteRef, key, confirm string) error {
	site, t, err := s.contentType(ctx, a, siteRef, key)
	if err != nil {
		return err
	}
	if err := needAdmin(a); err != nil {
		return err
	}
	confirm = strings.TrimSpace(confirm)
	if confirm != t.Name && confirm != t.Key {
		return errorf(Invalid, "to delete the content type, repeat its name %q", t.Name)
	}
	list, err := s.store.ContentTypes(ctx, site.ID)
	if err != nil {
		return storeError(err)
	}
	for _, other := range list {
		if other.ID == t.ID {
			continue
		}
		v, err := typeView(site, other)
		if err != nil {
			return err
		}
		if refersTo(v.Schema, t.Key) {
			return errorf(Conflict, "the content type %q refers to it; change its fields first", other.Name)
		}
	}
	if err := s.store.DeleteContentType(ctx, t.ID); err != nil {
		return storeError(err)
	}
	s.record(ctx, a, "type.delete", site.Name+" / "+t.Name, "key "+t.Key)
	return nil
}

// refersTo: a reference field of sc names the content type key.
func refersTo(sc schema.Schema, key string) bool {
	has := func(fields []schema.Field) bool {
		return slices.ContainsFunc(fields, func(f schema.Field) bool { return slices.Contains(f.Types, key) })
	}
	if has(sc.Fields) {
		return true
	}
	return slices.ContainsFunc(sc.Blocks, func(b schema.BlockType) bool { return has(b.Fields) })
}
