// Package content is the read API: websites and AI programs read a site's
// content below /content/<site>/, as JSON, as Markdown per entry and as an
// llms.txt per site. Published content of a public site is read without a
// key; a site that is not public needs a read key, and a preview key shows
// the drafts ("Authorization: Bearer <key>"). Who may read what is decided
// by internal/control; this package only translates.
//
//	GET /content/<site>                    the site and its content types (JSON)
//	GET /content/<site>/llms.txt           the content, for AI programs
//	GET /content/<site>/search             entries found by words (JSON): q, type, lang, limit, offset
//	GET /content/<site>/<type>             entries (JSON): lang, sort, limit, offset, resolve, filter.<field>
//	GET /content/<site>/<type>/<slug>      one entry (JSON): lang, resolve
//	GET /content/<site>/<type>/<slug>.md   one entry as Markdown: lang
//	GET /content/<site>/media/<id>/<name>  the content of a medium
//
// Answers carry an ETag and are answered 304 when it still matches. Public
// content may be kept by browsers and shared caches for cacheSeconds, read
// with a key only by the client, and previews not at all. Any web site may
// read the API from a browser (CORS).
package content

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/schema"
)

// Path is where the read API is served.
const Path = "/content/"

// cacheSeconds is how long published content may be kept before a cache
// asks again.
const cacheSeconds = 60

// llmsPerType bounds the entries of each content type listed in llms.txt.
const llmsPerType = 500

// contentSecurityPolicy: answers are data, never a page.
const contentSecurityPolicy = "default-src 'none'; frame-ancestors 'none'"

type server struct {
	svc     *control.Service
	baseURL func(*http.Request) string
}

// Handler returns the read API. baseURL tells the address OwnCMS is
// reached at for a request ("https://cms.example.com"), for the links in
// llms.txt and Markdown.
func Handler(svc *control.Service, baseURL func(*http.Request) string) http.Handler {
	s := &server{svc: svc, baseURL: baseURL}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /content/{site}", s.index)
	mux.HandleFunc("GET /content/{site}/{$}", s.index)
	mux.HandleFunc("GET /content/{site}/llms.txt", s.llms)
	mux.HandleFunc("GET /content/{site}/search", s.search)
	mux.HandleFunc("GET /content/{site}/{type}", s.list)
	mux.HandleFunc("GET /content/{site}/{type}/{slug}", s.entry)
	mux.HandleFunc("GET /content/{site}/media/{id}", s.medium)
	mux.HandleFunc("GET /content/{site}/media/{id}/{name}", s.medium)
	mux.HandleFunc("/content/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "nothing here; the content of a site is at /content/<site>")
	})
	return headers(mux)
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Access-Control-Allow-Origin", "*")
		switch r.Method {
		case http.MethodGet, http.MethodHead:
		case http.MethodOptions:
			h.Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Authorization, If-None-Match")
			h.Set("Access-Control-Max-Age", "86400")
			w.WriteHeader(http.StatusNoContent)
			return
		default:
			h.Set("Allow", "GET, HEAD, OPTIONS")
			writeError(w, http.StatusMethodNotAllowed, "the content can only be read here; change it through /api or /api/mcp")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// key returns the key of the request, "" for none; ok false when the
// Authorization header is there but not a bearer key.
func key(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return "", true
	}
	scheme, k, _ := strings.Cut(h, " ")
	k = strings.TrimSpace(k)
	return k, strings.EqualFold(scheme, "Bearer") && k != ""
}

// call runs fn with the request's key, or answers 401.
func call(w http.ResponseWriter, r *http.Request, fn func(key string)) {
	k, ok := key(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", `Bearer realm="owncms"`)
		writeError(w, http.StatusUnauthorized, `send a key as "Authorization: Bearer `+control.ReadKeyPrefix+`..."`)
		return
	}
	fn(k)
}

func (s *server) index(w http.ResponseWriter, r *http.Request) {
	if !onlyParams(w, r) {
		return
	}
	call(w, r, func(k string) {
		v, err := s.svc.ContentIndex(r.Context(), r.PathValue("site"), k)
		if err != nil {
			writeFailure(w, err)
			return
		}
		writeBody(w, r, "application/json", jsonBody(v), v.Preview, k != "")
	})
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	q, ok := query(w, r, true)
	if !ok {
		return
	}
	call(w, r, func(k string) {
		q.Base = s.base(r)
		v, err := s.svc.ContentEntries(r.Context(), r.PathValue("site"), k, r.PathValue("type"), q)
		if err != nil {
			writeFailure(w, err)
			return
		}
		writeBody(w, r, "application/json", jsonBody(v), v.Preview, k != "")
	})
}

// search finds entries by their words: q, and type, lang, limit, offset
// as for a list.
func (s *server) search(w http.ResponseWriter, r *http.Request) {
	if !onlyParams(w, r, "q", "type", "lang", "limit", "offset") {
		return
	}
	params := r.URL.Query()
	q := control.SearchQuery{Text: params.Get("q"), Type: params.Get("type"), Language: params.Get("lang")}
	for k, dst := range map[string]*int{"limit": &q.Limit, "offset": &q.Offset} {
		if v := params.Get(k); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("%s must be a whole number of 0 or more", k))
				return
			}
			*dst = n
		}
	}
	call(w, r, func(k string) {
		v, err := s.svc.ContentSearch(r.Context(), r.PathValue("site"), k, q)
		if err != nil {
			writeFailure(w, err)
			return
		}
		writeBody(w, r, "application/json", jsonBody(v), v.Preview, k != "")
	})
}

func (s *server) entry(w http.ResponseWriter, r *http.Request) {
	slug, md := strings.CutSuffix(r.PathValue("slug"), ".md")
	if !md && wantsMarkdown(r) {
		md = true
		w.Header().Add("Vary", "Accept")
	}
	if md {
		s.markdown(w, r, slug)
		return
	}
	q, ok := query(w, r, false)
	if !ok {
		return
	}
	call(w, r, func(k string) {
		q.Base = s.base(r)
		v, err := s.svc.ContentEntry(r.Context(), r.PathValue("site"), k, r.PathValue("type"), slug, q)
		if err != nil {
			writeFailure(w, err)
			return
		}
		writeBody(w, r, "application/json", jsonBody(v), v.Status != "", k != "")
	})
}

// wantsMarkdown: the client prefers Markdown to JSON (Accept).
func wantsMarkdown(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept"), ",") {
		mt, _, err := mime.ParseMediaType(strings.TrimSpace(part))
		if err != nil {
			continue
		}
		switch mt {
		case "text/markdown":
			return true
		case "application/json", "*/*":
			return false
		}
	}
	return false
}

func (s *server) markdown(w http.ResponseWriter, r *http.Request, slug string) {
	lang := r.URL.Query().Get("lang")
	if !onlyParams(w, r, "lang") {
		return
	}
	call(w, r, func(k string) {
		ctx := r.Context()
		site, err := s.svc.ContentIndex(ctx, r.PathValue("site"), k)
		if err != nil {
			writeFailure(w, err)
			return
		}
		i := slices.IndexFunc(site.Types, func(t control.ContentTypeInfo) bool { return t.Key == r.PathValue("type") })
		if i < 0 {
			writeError(w, http.StatusNotFound, fmt.Sprintf("the site has no content type %q", r.PathValue("type")))
			return
		}
		t := site.Types[i]
		if lang == "" {
			lang = site.DefaultLanguage
		}
		var refs []string
		for _, f := range t.Schema.Fields {
			if f.Kind == schema.Reference {
				refs = append(refs, f.Key)
			}
		}
		e, err := s.svc.ContentEntry(ctx, site.Key, k, t.Key, slug, control.ContentQuery{Language: lang, Resolve: refs, Base: s.base(r)})
		if err != nil {
			writeFailure(w, err)
			return
		}
		w.Header().Set("Content-Language", e.Language)
		writeBody(w, r, "text/markdown; charset=utf-8", Markdown(t, e, s.siteURL(r, site.Key)), site.Preview, k != "")
	})
}

func (s *server) llms(w http.ResponseWriter, r *http.Request) {
	lang := r.URL.Query().Get("lang")
	if !onlyParams(w, r, "lang") {
		return
	}
	call(w, r, func(k string) {
		site, err := s.svc.ContentOutline(r.Context(), r.PathValue("site"), k, lang, llmsPerType)
		if err != nil {
			writeFailure(w, err)
			return
		}
		writeBody(w, r, "text/plain; charset=utf-8", LLMs(site, s.siteURL(r, site.Key), lang), site.Preview, k != "")
	})
}

func (s *server) base(r *http.Request) string { return strings.TrimRight(s.baseURL(r), "/") }

func (s *server) siteURL(r *http.Request, site string) string {
	return s.base(r) + "/content/" + site
}

// medium delivers a medium's content, or a variant of an image (w,
// format). Its address has the medium's id, whose content never changes,
// so it may be kept for long; the name after it is only for people and
// downloads.
func (s *server) medium(w http.ResponseWriter, r *http.Request) {
	if !onlyParams(w, r, "w", "format") {
		return
	}
	v, ok := VariantOf(w, r)
	if !ok {
		return
	}
	call(w, r, func(k string) {
		c, err := s.svc.ContentMediumFile(r.Context(), r.PathValue("site"), k, r.PathValue("id"), v)
		if err != nil {
			writeFailure(w, err)
			return
		}
		defer c.Body.Close()
		ServeMedium(w, r, c, k == "")
	})
}

// VariantOf reads the variant asked for (w, format) and the client's
// Accept header; on a mistake it answers 400 and returns false.
func VariantOf(w http.ResponseWriter, r *http.Request) (control.Variant, bool) {
	q := r.URL.Query()
	v := control.Variant{Format: q.Get("format"), Accept: r.Header.Get("Accept")}
	if ws := q.Get("w"); ws != "" {
		n, err := strconv.Atoi(ws)
		if err != nil || n <= 0 {
			writeError(w, http.StatusBadRequest, "w must be a width in pixels")
			return v, false
		}
		v.Width = n
	}
	return v, true
}

// ServeMedium writes a medium's content (or a variant's) with its type,
// ETag and ranges. Its content may not run anything, even an SVG opened on
// its own. public: anyone may read it, so shared caches may keep it.
func ServeMedium(w http.ResponseWriter, r *http.Request, c control.MediumContent, public bool) {
	h := w.Header()
	h.Set("Content-Type", c.Type)
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; sandbox")
	h.Set("ETag", `"`+c.ETag+`"`)
	h.Add("Vary", "Authorization")
	if c.Vary {
		h.Add("Vary", "Accept")
	}
	disposition := "inline"
	if control.Attachment(c.Type) {
		disposition = "attachment"
	}
	name := c.Medium.Name
	if c.Type != c.Medium.Type {
		name = strings.TrimSuffix(name, path.Ext(name)) + extOf(c.Type)
	}
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name}))
	if public {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "private, max-age=31536000, immutable")
	}
	http.ServeContent(w, r, "", time.Time{}, c.Body)
}

// extOf is the file extension of an image type of a variant.
func extOf(typ string) string {
	switch typ {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/avif":
		return ".avif"
	}
	return ""
}

// LLMs writes the llms.txt of a site (https://llmstxt.org): what the site
// is, then per content type its entries as links to their Markdown.
func LLMs(site control.ContentSite, base, lang string) []byte {
	var b strings.Builder
	suffix := ".md"
	if lang != "" {
		suffix += "?lang=" + lang
	}
	fmt.Fprintf(&b, "# %s\n\n", oneLine(site.Name))
	fmt.Fprintf(&b, "> The content of %s. Each entry below links to its Markdown; without \".md\" it is JSON. %s describes the content types and their fields.\n",
		oneLine(site.Name), base)
	if site.Preview {
		b.WriteString("\nThis is a preview: it includes drafts that visitors do not see.\n")
	}
	if len(site.Languages) > 1 {
		fmt.Fprintf(&b, "\nLanguages: %s (default %s); add ?lang=<language> to a link for another one.\n",
			strings.Join(site.Languages, ", "), site.DefaultLanguage)
	}
	for _, t := range site.Types {
		if len(t.Entries) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s\n\n", oneLine(t.Name))
		if t.Description != "" {
			b.WriteString(oneLine(t.Description) + "\n\n")
		}
		for _, e := range t.Entries {
			title := e.Title
			if title == "" {
				title = e.Slug
			}
			fmt.Fprintf(&b, "- [%s](%s/%s/%s%s)\n", linkText(title), base, t.Key, e.Slug, suffix)
		}
		if t.Total > int64(len(t.Entries)) {
			fmt.Fprintf(&b, "- [All %d entries as JSON](%s/%s)\n", t.Total, base, t.Key)
		}
	}
	return []byte(b.String())
}

// onlyParams answers 400 when the request has a query parameter not in
// allowed, so a misspelt one is not silently ignored.
func onlyParams(w http.ResponseWriter, r *http.Request, allowed ...string) bool {
	for k := range r.URL.Query() {
		if !slices.Contains(allowed, k) {
			msg := fmt.Sprintf("there is no parameter %q here", k)
			if len(allowed) > 0 {
				msg += "; the parameters are " + strings.Join(allowed, ", ")
			}
			writeError(w, http.StatusBadRequest, msg)
			return false
		}
	}
	return true
}

// query reads the parameters of a list (list true) or of one entry.
func query(w http.ResponseWriter, r *http.Request, list bool) (control.ContentQuery, bool) {
	var q control.ContentQuery
	params := r.URL.Query()
	allowed := []string{"lang", "resolve"}
	if list {
		allowed = append(allowed, "sort", "limit", "offset", "filter.<field>")
	}
	for k, vals := range params {
		v := vals[len(vals)-1]
		switch {
		case k == "lang":
			q.Language = v
		case k == "resolve":
			for _, f := range strings.Split(v, ",") {
				if f = strings.TrimSpace(f); f != "" {
					q.Resolve = append(q.Resolve, f)
				}
			}
		case list && k == "sort":
			q.Sort = v
		case list && (k == "limit" || k == "offset"):
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("%s must be a whole number of 0 or more", k))
				return q, false
			}
			if k == "limit" {
				q.Limit = n
			} else {
				q.Offset = n
			}
		case list && strings.HasPrefix(k, "filter."):
			if q.Filters == nil {
				q.Filters = map[string]string{}
			}
			q.Filters[strings.TrimPrefix(k, "filter.")] = v
		default:
			writeError(w, http.StatusBadRequest, fmt.Sprintf("there is no parameter %q here; the parameters are %s", k, strings.Join(allowed, ", ")))
			return q, false
		}
	}
	return q, true
}

// jsonBody encodes an answer; content is not HTML, so "<" and "&" stay
// as they are.
func jsonBody(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		slog.Error("content: encode an answer", "err", err)
		return []byte(`{"error":"Something went wrong on the server"}` + "\n")
	}
	return b.Bytes()
}

// writeBody writes an answer with its ETag and how long it may be kept:
// a preview not at all, content read with a key only by the client.
func writeBody(w http.ResponseWriter, r *http.Request, contentType string, body []byte, preview, withKey bool) {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Add("Vary", "Authorization")
	if preview {
		h.Set("Cache-Control", "no-store")
	} else {
		sum := sha256.Sum256(body)
		etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:18]) + `"`
		h.Set("ETag", etag)
		scope := "public"
		if withKey {
			scope = "private"
		}
		h.Set("Cache-Control", fmt.Sprintf("%s, max-age=%d", scope, cacheSeconds))
		if etagMatches(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func etagMatches(header, etag string) bool {
	for _, v := range strings.Split(header, ",") {
		v = strings.TrimPrefix(strings.TrimSpace(v), "W/")
		if v == etag || v == "*" {
			return true
		}
	}
	return false
}

func writeError(w http.ResponseWriter, status int, msg string) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(jsonBody(map[string]string{"error": capitalize(msg)}))
}

// writeFailure maps an error of internal/control to an answer; internal
// errors are logged, never sent.
func writeFailure(w http.ResponseWriter, err error) {
	switch control.KindOf(err) {
	case control.NotFound:
		writeError(w, http.StatusNotFound, err.Error())
	case control.Invalid:
		writeError(w, http.StatusBadRequest, err.Error())
	case control.Unauthenticated:
		w.Header().Set("WWW-Authenticate", `Bearer realm="owncms"`)
		writeError(w, http.StatusUnauthorized, err.Error())
	default:
		slog.Error("content: request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "something went wrong on the server")
	}
}

func capitalize(msg string) string {
	if msg == "" {
		return msg
	}
	return strings.ToUpper(msg[:1]) + msg[1:]
}
