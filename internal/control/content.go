package control

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ownlabs-dev/owncms/internal/schema"
	"github.com/ownlabs-dev/owncms/internal/store"
)

// Reading content: what websites and AI programs read through the read API
// (internal/content). Visitors see what is published; with a preview key,
// the drafts. Entries in the bin and archived entries are never shown, and
// neither is anything about the people who wrote them.

const (
	// defaultContentPage and maxContentPage bound one page of entries.
	defaultContentPage = 20
	maxContentPage     = 100
	// maxFilterScan bounds how many entries of a content type are looked
	// at to filter by a field's value.
	maxFilterScan = 10_000
	// maxFilters and maxResolve bound a query.
	maxFilters = 10
	maxResolve = 10
	// maxOutline bounds the entries per content type in an outline.
	maxOutline = 1000
)

// ContentSite is what the read API tells about a site: its languages and
// content types with their fields.
type ContentSite struct {
	Key             string            `json:"key"`
	Name            string            `json:"name"`
	Languages       []string          `json:"languages"`
	DefaultLanguage string            `json:"default_language"`
	Preview         bool              `json:"preview,omitempty"`
	Types           []ContentTypeInfo `json:"types"`
}

// ContentTypeInfo is a content type as the read API shows it. Entries and
// Total are only set in an outline (ContentOutline).
type ContentTypeInfo struct {
	Key         string         `json:"key"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Schema      schema.Schema  `json:"schema"`
	Entries     []ContentEntry `json:"-"`
	Total       int64          `json:"-"`
}

// ContentEntry is an entry as the read API shows it: the published
// values, or with a preview key the draft and its status. Language is set
// when the values are in one language.
type ContentEntry struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Slug        string         `json:"slug"`
	Title       string         `json:"title"`
	Language    string         `json:"language,omitempty"`
	Status      string         `json:"status,omitempty"`
	Values      map[string]any `json:"values"`
	CreatedAt   time.Time      `json:"created_at"`
	PublishedAt *time.Time     `json:"published_at"`
	UpdatedAt   *time.Time     `json:"updated_at,omitempty"`
}

// ContentList is one page of entries, how many match in all and the page.
type ContentList struct {
	Entries []ContentEntry `json:"entries"`
	Total   int64          `json:"total"`
	Limit   int            `json:"limit"`
	Offset  int            `json:"offset"`
	Preview bool           `json:"preview,omitempty"`
}

// ContentQuery selects and shapes entries. Language "" keeps every
// language; else translatable fields hold the value in that language (or
// the default language). Sort is "published_at", "created_at",
// "updated_at" or "slug", with "-" in front from the highest ("" is
// "-published_at", in a preview "-updated_at"). Filters keep entries whose
// field (key) has the value, or holds it when the field holds a list.
// Resolve names reference fields whose entries are put in place of their
// ids.
type ContentQuery struct {
	Language string
	Sort     string
	Limit    int
	Offset   int
	Filters  map[string]string
	Resolve  []string
	// Base is where the read API is reached ("https://cms.example.com"),
	// for the addresses of media.
	Base string
}

// ContentIndex returns the site with its content types.
func (s *Service) ContentIndex(ctx context.Context, siteKey, key string) (ContentSite, error) {
	r, err := s.reader(ctx, siteKey, key)
	if err != nil {
		return ContentSite{}, err
	}
	types, err := s.store.ContentTypes(ctx, r.site.ID)
	if err != nil {
		return ContentSite{}, storeError(err)
	}
	out := ContentSite{Key: r.site.Key, Name: r.site.Name, Languages: r.site.Languages, DefaultLanguage: r.site.DefaultLanguage,
		Preview: r.preview, Types: make([]ContentTypeInfo, 0, len(types))}
	for _, st := range types {
		t, err := typeView(r.site, st)
		if err != nil {
			return ContentSite{}, err
		}
		out.Types = append(out.Types, ContentTypeInfo{Key: t.Key, Name: t.Name, Description: t.Description, Schema: t.Schema})
	}
	return out, nil
}

// ContentOutline is ContentIndex with the newest entries of each content
// type (at most perType, without their values), for an overview such as
// llms.txt.
func (s *Service) ContentOutline(ctx context.Context, siteKey, key, language string, perType int) (ContentSite, error) {
	r, err := s.reader(ctx, siteKey, key)
	if err != nil {
		return ContentSite{}, err
	}
	lang, err := contentLanguage(r.site, language)
	if err != nil {
		return ContentSite{}, err
	}
	if lang == "" {
		lang = r.site.DefaultLanguage
	}
	perType = min(max(perType, 1), maxOutline)
	types, err := s.store.ContentTypes(ctx, r.site.ID)
	if err != nil {
		return ContentSite{}, storeError(err)
	}
	out := ContentSite{Key: r.site.Key, Name: r.site.Name, Languages: r.site.Languages, DefaultLanguage: r.site.DefaultLanguage,
		Preview: r.preview, Types: make([]ContentTypeInfo, 0, len(types))}
	for _, st := range types {
		t, err := typeView(r.site, st)
		if err != nil {
			return ContentSite{}, err
		}
		f := r.filter(st.ID)
		f.Sort, f.Limit = r.defaultSort(), perType
		list, total, err := s.store.Entries(ctx, f)
		if err != nil {
			return ContentSite{}, storeError(err)
		}
		info := ContentTypeInfo{Key: t.Key, Name: t.Name, Description: t.Description, Schema: t.Schema, Total: total,
			Entries: make([]ContentEntry, len(list))}
		for i, e := range list {
			v := r.entryView(t, e, lang)
			v.Values = nil
			info.Entries[i] = v
		}
		out.Types = append(out.Types, info)
	}
	return out, nil
}

// ContentEntries lists the entries of a content type a reader sees.
func (s *Service) ContentEntries(ctx context.Context, siteKey, key, typeKey string, q ContentQuery) (ContentList, error) {
	r, err := s.reader(ctx, siteKey, key)
	if err != nil {
		return ContentList{}, err
	}
	t, st, err := s.contentTypeOf(ctx, r, typeKey)
	if err != nil {
		return ContentList{}, err
	}
	lang, err := contentLanguage(r.site, q.Language)
	if err != nil {
		return ContentList{}, err
	}
	resolve, err := resolveFields(t, q.Resolve)
	if err != nil {
		return ContentList{}, err
	}
	filters, err := contentFilters(t, q.Filters)
	if err != nil {
		return ContentList{}, err
	}
	f := r.filter(st.ID)
	if f.Sort, f.Asc, err = r.sort(q.Sort); err != nil {
		return ContentList{}, err
	}
	limit, offset := q.Limit, max(q.Offset, 0)
	if limit <= 0 {
		limit = defaultContentPage
	}
	limit = min(limit, maxContentPage)
	out := ContentList{Entries: []ContentEntry{}, Limit: limit, Offset: offset, Preview: r.preview}

	var page []store.Entry
	if len(filters) == 0 {
		f.Limit, f.Offset = limit, offset
		if page, out.Total, err = s.store.Entries(ctx, f); err != nil {
			return ContentList{}, storeError(err)
		}
	} else {
		// Values are JSON, so a field's value is compared here: page
		// through the entries, keep those that match.
		var matched []store.Entry
		f.Limit = 500
		for f.Offset = 0; ; f.Offset += f.Limit {
			list, total, err := s.store.Entries(ctx, f)
			if err != nil {
				return ContentList{}, storeError(err)
			}
			if total > maxFilterScan {
				return ContentList{}, errorf(Invalid, "filtering by a field works on content types with at most %d entries; this one has %d, so leave the filter out and page through them", maxFilterScan, total)
			}
			for _, e := range list {
				if matches(t.Schema, r.values(e), lang, r.site.DefaultLanguage, filters) {
					matched = append(matched, e)
				}
			}
			if len(list) < f.Limit {
				break
			}
		}
		out.Total = int64(len(matched))
		page = matched[min(offset, len(matched)):min(offset+limit, len(matched))]
	}
	for _, e := range page {
		out.Entries = append(out.Entries, r.entryView(t, e, lang))
	}
	if err := s.expandMedia(ctx, r, out.Entries, map[string]schema.Schema{t.Key: t.Schema}, lang, q.Base); err != nil {
		return ContentList{}, err
	}
	if err := s.resolve(ctx, r, t, out.Entries, resolve, lang, q.Base); err != nil {
		return ContentList{}, err
	}
	return out, nil
}

// ContentEntry returns the entry of a content type with the slug, if the
// reader sees it. Only q.Language and q.Resolve apply.
func (s *Service) ContentEntry(ctx context.Context, siteKey, key, typeKey, slug string, q ContentQuery) (ContentEntry, error) {
	r, err := s.reader(ctx, siteKey, key)
	if err != nil {
		return ContentEntry{}, err
	}
	t, st, err := s.contentTypeOf(ctx, r, typeKey)
	if err != nil {
		return ContentEntry{}, err
	}
	lang, err := contentLanguage(r.site, q.Language)
	if err != nil {
		return ContentEntry{}, err
	}
	resolve, err := resolveFields(t, q.Resolve)
	if err != nil {
		return ContentEntry{}, err
	}
	e, err := s.store.EntryBySlug(ctx, st.ID, strings.ToLower(slug))
	if errors.Is(err, store.ErrNotFound) || (err == nil && !r.sees(e)) {
		return ContentEntry{}, errEntryNotFound
	}
	if err != nil {
		return ContentEntry{}, storeError(err)
	}
	list := []ContentEntry{r.entryView(t, e, lang)}
	if err := s.expandMedia(ctx, r, list, map[string]schema.Schema{t.Key: t.Schema}, lang, q.Base); err != nil {
		return ContentEntry{}, err
	}
	if err := s.resolve(ctx, r, t, list, resolve, lang, q.Base); err != nil {
		return ContentEntry{}, err
	}
	return list[0], nil
}

// contentTypeOf finds a content type of the reader's site by key.
func (s *Service) contentTypeOf(ctx context.Context, r contentReader, typeKey string) (ContentType, store.ContentType, error) {
	st, err := s.store.ContentType(ctx, r.site.ID, typeKey)
	if errors.Is(err, store.ErrNotFound) {
		return ContentType{}, store.ContentType{}, errorf(NotFound, "the site has no content type %q", typeKey)
	}
	if err != nil {
		return ContentType{}, store.ContentType{}, storeError(err)
	}
	t, err := typeView(r.site, st)
	return t, st, err
}

// contentLanguage checks a language asked for; "" stays "".
func contentLanguage(site store.Site, lang string) (string, error) {
	if strings.TrimSpace(lang) == "" {
		return "", nil
	}
	l, ok := normalizeLanguage(lang)
	if !ok || !slices.Contains(site.Languages, l) {
		return "", errorf(Invalid, "the site has no language %q; its languages are %s", strings.TrimSpace(lang), strings.Join(site.Languages, ", "))
	}
	return l, nil
}

// filter selects the entries the reader sees: not archived (and, by the
// store, not in the bin), and published unless it is a preview.
func (r contentReader) filter(typeID string) store.EntryFilter {
	return store.EntryFilter{TypeID: typeID, Published: !r.preview}
}

func (r contentReader) sees(e store.Entry) bool {
	return e.DeletedAt == nil && !e.Archived && (r.preview || e.Published != "")
}

func (r contentReader) defaultSort() string {
	if r.preview {
		return "updated_at"
	}
	return "published_at"
}

// sort reads a sort order of ContentQuery.
func (r contentReader) sort(v string) (string, bool, error) {
	if v == "" {
		return r.defaultSort(), false, nil
	}
	col, asc := strings.CutPrefix(v, "-")
	asc = !asc
	switch col {
	case "published_at", "created_at", "updated_at", "slug":
		return col, asc, nil
	}
	return "", false, errorf(Invalid, "entries can be sorted by published_at, created_at, updated_at or slug, with \"-\" in front for the highest first; not by %q", v)
}

// values are the values the reader sees of an entry.
func (r contentReader) values(e store.Entry) map[string]any {
	raw := e.Published
	if r.preview {
		raw = e.Draft
	}
	v := decodeValues(raw)
	if v == nil {
		v = map[string]any{}
	}
	return v
}

func (r contentReader) entryView(t ContentType, e store.Entry, lang string) ContentEntry {
	all := r.values(e)
	values := all
	langs := append([]string{r.site.DefaultLanguage}, r.site.Languages...)
	if lang != "" {
		values = t.Schema.Localize(all, lang, r.site.DefaultLanguage)
		langs = append([]string{lang}, langs...)
	}
	v := ContentEntry{ID: e.ID, Type: t.Key, Slug: e.Slug, Title: t.Schema.Title(all, langs...), Language: lang,
		Values: values, CreatedAt: e.CreatedAt, PublishedAt: e.PublishedAt}
	if r.preview {
		updated := e.UpdatedAt
		v.UpdatedAt = &updated
		v.Status = StatusDraft
		switch {
		case e.Published != "" && e.Published == e.Draft:
			v.Status = StatusPublished
		case e.Published != "":
			v.Status = StatusChanged
		}
	}
	return v
}

// resolveFields checks the fields to resolve: reference fields of t.
func resolveFields(t ContentType, keys []string) ([]schema.Field, error) {
	if len(keys) > maxResolve {
		return nil, errorf(Invalid, "at most %d fields can be resolved at once", maxResolve)
	}
	var out []schema.Field
	for _, k := range keys {
		f, ok := t.Schema.Field(k)
		if !ok || f.Kind != schema.Reference {
			return nil, errorf(Invalid, "%q is not a reference field of %s; only reference fields can be resolved", k, t.Name)
		}
		if !slices.ContainsFunc(out, func(o schema.Field) bool { return o.Key == k }) {
			out = append(out, f)
		}
	}
	return out, nil
}

// resolve puts the entries that the fields refer to in place of their ids,
// as the reader sees them (in lang). An entry the reader does not see is
// left out of a list, and a single reference to one becomes null.
func (s *Service) resolve(ctx context.Context, r contentReader, t ContentType, list []ContentEntry, fields []schema.Field, lang, base string) error {
	if len(fields) == 0 || len(list) == 0 {
		return nil
	}
	ids := []string{}
	for _, e := range list {
		for _, f := range fields {
			eachRef(e.Values[f.Key], func(id string) {
				if !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			})
		}
	}
	found, err := s.store.EntriesByID(ctx, r.site.ID, ids)
	if err != nil {
		return storeError(err)
	}
	types := map[string]ContentType{}
	byID := map[string]ContentEntry{}
	for _, e := range found {
		if !r.sees(e) {
			continue
		}
		rt, ok := types[e.TypeID]
		if !ok {
			st, err := s.store.ContentTypeByID(ctx, r.site.ID, e.TypeID)
			if err != nil {
				return storeError(err)
			}
			if rt, err = typeView(r.site, st); err != nil {
				return err
			}
			types[e.TypeID] = rt
		}
		byID[e.ID] = r.entryView(rt, e, lang)
	}
	// The referenced entries' media, in one go.
	refList := make([]ContentEntry, 0, len(byID))
	schemas := map[string]schema.Schema{}
	for _, e := range byID {
		refList = append(refList, e)
	}
	for _, rt := range types {
		schemas[rt.Key] = rt.Schema
	}
	if err := s.expandMedia(ctx, r, refList, schemas, lang, base); err != nil {
		return err
	}
	for _, e := range list {
		for _, f := range fields {
			v, ok := e.Values[f.Key]
			if !ok {
				continue
			}
			if m, isMap := v.(map[string]any); isMap && f.Translatable {
				for l, lv := range m {
					m[l] = replaceRefs(lv, byID)
				}
				continue
			}
			e.Values[f.Key] = replaceRefs(v, byID)
		}
	}
	return nil
}

// eachRef calls fn with each id of a reference field's value (one id, a
// list of them, or that per language).
func eachRef(v any, fn func(string)) {
	switch x := v.(type) {
	case string:
		fn(x)
	case []any:
		for _, item := range x {
			if id, ok := item.(string); ok {
				fn(id)
			}
		}
	case map[string]any:
		for _, lv := range x {
			eachRef(lv, fn)
		}
	}
}

func replaceRefs(v any, byID map[string]ContentEntry) any {
	switch x := v.(type) {
	case string:
		if e, ok := byID[x]; ok {
			return e
		}
		return nil
	case []any:
		out := []any{}
		for _, item := range x {
			if id, ok := item.(string); ok {
				if e, ok := byID[id]; ok {
					out = append(out, e)
				}
			}
		}
		return out
	}
	return v
}

// contentFilter is one filter of a query: field f has value want.
type contentFilter struct {
	f    schema.Field
	want any
}

// contentFilters checks the filters of a query.
func contentFilters(t ContentType, in map[string]string) ([]contentFilter, error) {
	if len(in) > maxFilters {
		return nil, errorf(Invalid, "at most %d filters can be used at once", maxFilters)
	}
	var out []contentFilter
	for _, key := range slices.Sorted(maps.Keys(in)) {
		raw := in[key]
		f, ok := t.Schema.Field(key)
		if !ok {
			return nil, errorf(Invalid, "%s has no field %q to filter by", t.Name, key)
		}
		var want any = raw
		switch f.Kind {
		case schema.Markdown, schema.Blocks:
			return nil, errorf(Invalid, "field %q cannot be filtered by; filter by a text, number, yes/no, date, choice, reference or list field", key)
		case schema.Number:
			n, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				return nil, errorf(Invalid, "field %q is a number; filter by a number, not %q", key, raw)
			}
			want = n
		case schema.Boolean:
			b, err := strconv.ParseBool(raw)
			if err != nil {
				return nil, errorf(Invalid, "field %q is true or false; filter by true or false, not %q", key, raw)
			}
			want = b
		}
		out = append(out, contentFilter{f: f, want: want})
	}
	return out, nil
}

// matches tells whether values pass every filter, looking at
// translatable fields in lang (or the default language).
func matches(sc schema.Schema, values map[string]any, lang, def string, filters []contentFilter) bool {
	if lang == "" {
		lang = def
	}
	local := sc.Localize(values, lang, def)
	for _, fl := range filters {
		v, ok := local[fl.f.Key]
		if !ok {
			return false
		}
		if list, isList := v.([]any); isList {
			if !slices.Contains(list, fl.want) {
				return false
			}
			continue
		}
		if v != fl.want {
			return false
		}
	}
	return true
}

// ContentMedium is a medium as the read API shows it in an entry's
// values: where to get it and what it is. Alt is the text in the language
// asked for (or the default language), else every language.
type ContentMedium struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Size   int64  `json:"size"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
	Alt    any    `json:"alt"`
	// Srcset offers smaller widths of an image in WebP, for <img srcset>.
	Srcset string `json:"srcset,omitempty"`
}

// MediumPath is the address of a medium's content below the read API's
// base.
func MediumPath(site, id, name string) string {
	return "/content/" + site + "/media/" + id + "/" + url.PathEscape(name)
}

// expandMedia puts the media of medium fields in place of their ids, in
// the entries' values (schemas by content type key). A medium that is gone
// is left out of a list and a single one becomes null.
func (s *Service) expandMedia(ctx context.Context, r contentReader, list []ContentEntry, schemas map[string]schema.Schema, lang, base string) error {
	ids := []string{}
	for _, e := range list {
		mapMedia(schemas[e.Type], e.Values, func(id string) any {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
			return id
		})
	}
	if len(ids) == 0 {
		return nil
	}
	found, err := s.store.MediaByID(ctx, r.site.ID, ids)
	if err != nil {
		return storeError(err)
	}
	byID := map[string]ContentMedium{}
	for _, m := range found {
		v := mediumView(r.site, m)
		cm := ContentMedium{ID: v.ID, URL: strings.TrimRight(base, "/") + MediumPath(r.site.Key, v.ID, v.Name), Name: v.Name, Type: v.Type,
			Size: v.Size, Width: v.Width, Height: v.Height, Alt: v.Alt}
		cm.Srcset = srcset(cm.URL, v)
		if lang != "" {
			alt, ok := v.Alt[lang]
			if !ok {
				alt = v.Alt[r.site.DefaultLanguage]
			}
			cm.Alt = alt
		}
		byID[m.ID] = cm
	}
	for _, e := range list {
		mapMedia(schemas[e.Type], e.Values, func(id string) any {
			if m, ok := byID[id]; ok {
				return m
			}
			return nil
		})
	}
	return nil
}

// mapMedia replaces each medium id in values by what fn returns for it
// (nil leaves it out of a list), in medium fields, per language and inside
// blocks.
func mapMedia(sc schema.Schema, values map[string]any, fn func(id string) any) {
	var apply func(f schema.Field, v any) any
	apply = func(f schema.Field, v any) any {
		switch f.Kind {
		case schema.Medium:
			switch x := v.(type) {
			case string:
				return fn(x)
			case []any:
				out := []any{}
				for _, item := range x {
					if id, ok := item.(string); ok {
						if m := fn(id); m != nil {
							out = append(out, m)
						}
					}
				}
				return out
			}
		case schema.Blocks:
			list, _ := v.([]any)
			for _, item := range list {
				b, _ := item.(map[string]any)
				typ, _ := b["type"].(string)
				bt, ok := sc.Block(typ)
				fields, _ := b["fields"].(map[string]any)
				if !ok || fields == nil {
					continue
				}
				for _, bf := range bt.Fields {
					if fv, ok := fields[bf.Key]; ok {
						fields[bf.Key] = apply(bf, fv)
					}
				}
			}
		}
		return v
	}
	for _, f := range sc.Fields {
		if f.Kind != schema.Medium && f.Kind != schema.Blocks {
			continue
		}
		v, ok := values[f.Key]
		if !ok {
			continue
		}
		if m, isMap := v.(map[string]any); isMap && f.Translatable {
			for l, lv := range m {
				m[l] = apply(f, lv)
			}
			continue
		}
		values[f.Key] = apply(f, v)
	}
}

// ContentMediumFile opens a medium of a site for the read API, if the
// reader may read the site.
func (s *Service) ContentMediumFile(ctx context.Context, siteKey, key, id string, v Variant) (MediumContent, error) {
	r, err := s.reader(ctx, siteKey, key)
	if err != nil {
		return MediumContent{}, err
	}
	m, err := s.store.Medium(ctx, r.site.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		return MediumContent{}, errMediumNotFound
	}
	if err != nil {
		return MediumContent{}, storeError(err)
	}
	return s.mediumContent(ctx, r.site, m, v)
}
