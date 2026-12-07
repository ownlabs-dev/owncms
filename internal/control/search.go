package control

import (
	"context"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ownlabs-dev/owncms/internal/schema"
	"github.com/ownlabs-dev/owncms/internal/store"
)

// Search finds entries of a site by their words, in the administration and
// for AI programs (Search: drafts or published values, for anyone who sees
// the site, read-only tokens too) and through the read API (ContentSearch:
// what the reader sees). An entry is found by its title and the text of
// its text, markdown and list fields, also inside blocks, per language;
// archived entries and those in the bin are never found. The index is
// kept by the store in the same transaction as each entry (searchDocs).

const (
	// maxSearchLen and maxSearchTerms bound a search.
	maxSearchLen   = 200
	maxSearchTerms = 10
	// defaultSearchPage and maxSearchPage bound one page of results.
	defaultSearchPage = 20
	maxSearchPage     = 100
	// snippetRunes is about how long a snippet is.
	snippetRunes = 200
	// indexBatch is how many entries are indexed in one transaction when
	// the index is built.
	indexBatch = 200
)

// SearchQuery is a search. Text is what to look for: entries with every
// word of it are found, each word also as the start of a longer one.
// Type and Language narrow it ("" for all); Status is "" or "draft" to
// search the drafts, "published" for the published values (Search only).
type SearchQuery struct {
	Text     string
	Type     string
	Language string
	Status   string
	Limit    int
	Offset   int
}

// SearchResult is an entry found: Title in the language it was found in
// (Language), Snippet the part of its text with the first match (plain
// text), Rank how well it matched (higher is better, comparable within one
// search only). Status is the entry's state (not in the read API, except
// in a preview).
type SearchResult struct {
	ID       string  `json:"id"`
	Type     string  `json:"type"`
	Slug     string  `json:"slug"`
	Title    string  `json:"title"`
	Language string  `json:"language"`
	Snippet  string  `json:"snippet"`
	Status   string  `json:"status,omitempty"`
	Rank     float64 `json:"rank"`
}

// SearchResults is one page of results and how many there are in all (at
// most store.MaxSearchScan).
type SearchResults struct {
	Results []SearchResult `json:"results"`
	Total   int64          `json:"total"`
	Limit   int            `json:"limit"`
	Offset  int            `json:"offset"`
	Preview bool           `json:"preview,omitempty"`
}

// Search finds entries of a site for an actor who sees it: their drafts,
// or with Status "published" their published values.
func (s *Service) Search(ctx context.Context, a Actor, siteRef string, q SearchQuery) (SearchResults, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return SearchResults{}, err
	}
	published := false
	switch q.Status {
	case "", StatusDraft:
	case StatusPublished:
		published = true
	default:
		return SearchResults{}, errorf(Invalid, "the status to search must be empty, %q or %q", StatusDraft, StatusPublished)
	}
	return s.search(ctx, site, q, published, true)
}

// ContentSearch finds the entries a reader of the read API sees: the
// published ones, with a preview key the drafts.
func (s *Service) ContentSearch(ctx context.Context, siteKey, key string, q SearchQuery) (SearchResults, error) {
	r, err := s.reader(ctx, siteKey, key)
	if err != nil {
		return SearchResults{}, err
	}
	q.Status = ""
	out, err := s.search(ctx, r.site, q, !r.preview, r.preview)
	out.Preview = r.preview
	return out, err
}

// searchTerms checks the text of a search and returns its words.
func searchTerms(text string) ([]string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errorf(Invalid, "the search text is empty; say what to look for")
	}
	if utf8.RuneCountInString(text) > maxSearchLen {
		return nil, errorf(Invalid, "the search text can have at most %d characters", maxSearchLen)
	}
	var terms []string
	for _, t := range store.SearchTerms(text) {
		if !slices.Contains(terms, t) {
			terms = append(terms, t)
		}
	}
	if len(terms) > maxSearchTerms {
		return nil, errorf(Invalid, "the search can have at most %d words; leave some out", maxSearchTerms)
	}
	return terms, nil
}

func (s *Service) search(ctx context.Context, site store.Site, q SearchQuery, published, withStatus bool) (SearchResults, error) {
	terms, err := searchTerms(q.Text)
	if err != nil {
		return SearchResults{}, err
	}
	limit, offset := q.Limit, max(q.Offset, 0)
	if limit <= 0 {
		limit = defaultSearchPage
	}
	limit = min(limit, maxSearchPage)
	out := SearchResults{Results: []SearchResult{}, Limit: limit, Offset: offset}
	sq := store.SearchQuery{SiteID: site.ID, Terms: terms, Published: published, Langs: site.Languages, Limit: limit, Offset: offset}
	if q.Language != "" {
		lang, err := contentLanguage(site, q.Language)
		if err != nil {
			return SearchResults{}, err
		}
		sq.Langs = []string{lang}
	}
	stored, err := s.store.ContentTypes(ctx, site.ID)
	if err != nil {
		return SearchResults{}, storeError(err)
	}
	types := map[string]ContentType{}
	for _, st := range stored {
		t, err := typeView(site, st)
		if err != nil {
			return SearchResults{}, err
		}
		types[st.ID] = t
		if q.Type != "" && t.Key == strings.ToLower(strings.TrimSpace(q.Type)) {
			sq.TypeID = st.ID
		}
	}
	if q.Type != "" && sq.TypeID == "" {
		return SearchResults{}, errorf(NotFound, "the site has no content type %q", strings.TrimSpace(q.Type))
	}
	if len(terms) == 0 {
		return out, nil // only signs, nothing to look for
	}
	hits, total, err := s.store.Search(ctx, sq)
	if err != nil {
		return SearchResults{}, storeError(err)
	}
	out.Total = total
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = h.EntryID
	}
	entries, err := s.store.EntriesByID(ctx, site.ID, ids)
	if err != nil {
		return SearchResults{}, storeError(err)
	}
	for _, h := range hits {
		i := slices.IndexFunc(entries, func(e store.Entry) bool { return e.ID == h.EntryID })
		if i < 0 {
			continue
		}
		e := entries[i]
		t, ok := types[e.TypeID]
		if !ok {
			continue
		}
		raw := e.Draft
		if published {
			raw = e.Published
		}
		title, body := entryText(t.Schema, t.Schema.Localize(decodeValues(raw), h.Lang, site.DefaultLanguage))
		r := SearchResult{ID: e.ID, Type: t.Key, Slug: e.Slug, Title: title, Language: h.Lang, Snippet: snippet(body, terms), Rank: h.Rank}
		if withStatus {
			r.Status = s.entryView(site, t, e).Status
		}
		out.Results = append(out.Results, r)
	}
	return out, nil
}

// searchDocs is the text entry e is found by: per language of the site,
// for its draft and its published values. The store keeps only what
// applies (nothing while archived or in the bin).
func searchDocs(site store.Site, sc schema.Schema, e store.Entry) []store.SearchDoc {
	out := []store.SearchDoc{}
	for _, v := range []struct {
		raw       string
		published bool
	}{{e.Draft, false}, {e.Published, true}} {
		if v.raw == "" {
			continue
		}
		values := decodeValues(v.raw)
		for _, lang := range site.Languages {
			title, body := entryText(sc, sc.Localize(values, lang, site.DefaultLanguage))
			if strings.TrimSpace(title+body) == "" {
				continue
			}
			out = append(out, store.SearchDoc{Lang: lang, Published: v.published, Title: title, Body: body})
		}
	}
	return out
}

// withSearch returns e with the text it is found by, for writing it.
func withSearch(site store.Site, sc schema.Schema, e store.Entry) store.Entry {
	e.Search = searchDocs(site, sc, e)
	return e
}

// entryText is the title of values in one language (Schema.Localize) and
// the rest of its text: text, markdown (as plain text) and list fields,
// also inside blocks, one field per line.
func entryText(sc schema.Schema, values map[string]any) (string, string) {
	// The title is the first text field (Schema.Title), at the top only.
	titleKey := ""
	if i := slices.IndexFunc(sc.Fields, func(f schema.Field) bool { return f.Kind == schema.Text }); i >= 0 {
		titleKey = sc.Fields[i].Key
	}
	title, _ := values[titleKey].(string)
	var body []string
	var walk func(fields []schema.Field, vals map[string]any, top bool)
	walk = func(fields []schema.Field, vals map[string]any, top bool) {
		for _, f := range fields {
			v, ok := vals[f.Key]
			if !ok || (top && f.Key == titleKey) {
				continue
			}
			switch f.Kind {
			case schema.Text:
				t, _ := v.(string)
				body = append(body, t)
			case schema.Markdown:
				t, _ := v.(string)
				body = append(body, plainMarkdown(t))
			case schema.List:
				items, _ := v.([]any)
				for _, it := range items {
					if t, ok := it.(string); ok {
						body = append(body, t)
					}
				}
			case schema.Blocks:
				items, _ := v.([]any)
				for _, it := range items {
					b, _ := it.(map[string]any)
					typ, _ := b["type"].(string)
					bf, _ := b["fields"].(map[string]any)
					if bt, ok := sc.Block(typ); ok {
						walk(bt.Fields, bf, false)
					}
				}
			}
		}
	}
	walk(sc.Fields, values, true)
	return oneLineText(title), strings.Join(body, "\n")
}

var (
	mdImage  = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	mdLink   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	mdTag    = regexp.MustCompile(`<[^>]{0,200}>`)
	mdMarker = regexp.MustCompile("(?m)^\\s{0,3}(#{1,6}|>+|[-*+]|\\d+[.)])\\s+|[*_`~]+|^\\s*[-=]{3,}\\s*$")
)

// plainMarkdown is Markdown as plain text, roughly: the text of links and
// images without their addresses, no tags and no marks of emphasis,
// headings, quotes or lists.
func plainMarkdown(md string) string {
	md = mdImage.ReplaceAllString(md, "$1")
	md = mdLink.ReplaceAllString(md, "$1")
	md = mdTag.ReplaceAllString(md, " ")
	return mdMarker.ReplaceAllString(md, "")
}

func oneLineText(s string) string { return strings.Join(strings.Fields(s), " ") }

// snippet is a part of text around the first word that matches a term
// (on one line, at most about snippetRunes long, "…" where cut), or the
// start of text when no word does (the match is in the title).
func snippet(text string, terms []string) string {
	runes := []rune(oneLineText(text))
	if len(runes) <= snippetRunes {
		return string(runes)
	}
	at := 0
	isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) }
	for i := 0; i < len(runes); {
		if !isWord(runes[i]) {
			i++
			continue
		}
		j := i
		for j < len(runes) && isWord(runes[j]) {
			j++
		}
		w := store.SearchTerms(string(runes[i:j]))
		if len(w) == 1 && slices.ContainsFunc(terms, func(t string) bool { return strings.HasPrefix(w[0], t) }) {
			at = i
			break
		}
		i = j
	}
	start := max(0, at-snippetRunes/4)
	for start > 0 && start < at && runes[start-1] != ' ' {
		start++
	}
	end := min(len(runes), start+snippetRunes)
	if end < len(runes) {
		for e := end; e > at; e-- {
			if runes[e] == ' ' {
				end = e
				break
			}
		}
	}
	out := strings.TrimSpace(string(runes[start:end]))
	if start > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return out
}

// buildSearchIndex indexes every entry when the index is empty: it is new
// (an instance from before search) or was lost. It runs at start.
func (s *Service) buildSearchIndex(ctx context.Context) error {
	empty, err := s.store.SearchIndexEmpty(ctx)
	if err != nil || !empty {
		return err
	}
	sites, err := s.store.Sites(ctx, nil)
	if err != nil {
		return err
	}
	n := 0
	for _, site := range sites {
		k, err := s.indexSite(ctx, site)
		if err != nil {
			return err
		}
		n += k
	}
	if n > 0 {
		slog.Info("built the search index", "entries", n)
	}
	return nil
}

// indexSite replaces the search documents of every entry of a site, in
// transactions of indexBatch entries, and returns how many it indexed.
func (s *Service) indexSite(ctx context.Context, site store.Site) (int, error) {
	types, err := s.store.ContentTypes(ctx, site.ID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, st := range types {
		t, err := typeView(site, st)
		if err != nil {
			return n, err
		}
		list, err := s.store.AllEntries(ctx, st.ID)
		if err != nil {
			return n, err
		}
		for len(list) > 0 {
			chunk := list[:min(indexBatch, len(list))]
			list = list[len(chunk):]
			batch := make([]store.Entry, len(chunk))
			for i, e := range chunk {
				batch[i] = withSearch(site, t.Schema, e)
			}
			if err := s.store.IndexEntries(ctx, batch); err != nil {
				return n, err
			}
			n += len(batch)
		}
	}
	return n, nil
}
