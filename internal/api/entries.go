package api

import (
	"net/http"
	"strconv"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// Entries: listed and added per content type, everything else by the
// entry's id (or "<type>/<slug>", escaped as one path segment) below the
// site.
func (s *Server) entryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sites/{site}/types/{key}/entries", s.listEntries)
	mux.HandleFunc("POST /api/sites/{site}/types/{key}/entries", s.createEntry)
	mux.HandleFunc("GET /api/sites/{site}/entries/{ref}", s.getEntry)
	mux.HandleFunc("PATCH /api/sites/{site}/entries/{ref}", s.updateEntry)
	mux.HandleFunc("DELETE /api/sites/{site}/entries/{ref}", s.deleteEntry)
	mux.HandleFunc("POST /api/sites/{site}/entries/{ref}/publish", s.publishEntry)
	mux.HandleFunc("POST /api/sites/{site}/entries/{ref}/unpublish", s.unpublishEntry)
	mux.HandleFunc("POST /api/sites/{site}/entries/{ref}/archive", s.archiveEntry)
	mux.HandleFunc("POST /api/sites/{site}/entries/{ref}/unarchive", s.unarchiveEntry)
	mux.HandleFunc("POST /api/sites/{site}/entries/{ref}/restore", s.restoreEntry)
	mux.HandleFunc("GET /api/sites/{site}/search", s.searchEntries)
}

// searchEntries: ?q= (the words), ?type=, ?lang=, ?status= (empty or
// draft: the drafts; published), ?limit=, ?offset=.
func (s *Server) searchEntries(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	v, err := s.Control.Search(r.Context(), actorOf(r), r.PathValue("site"), control.SearchQuery{Text: q.Get("q"),
		Type: q.Get("type"), Language: q.Get("lang"), Status: q.Get("status"), Limit: limit, Offset: offset})
	answer(w, http.StatusOK, v, err)
}

// listEntries: ?status= (empty, published, archived, deleted), ?limit=,
// ?offset=.
func (s *Server) listEntries(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	v, err := s.Control.Entries(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("key"),
		control.EntryQuery{Status: q.Get("status"), Limit: limit, Offset: offset})
	answer(w, http.StatusOK, v, err)
}

func (s *Server) getEntry(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.Entry(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("ref"))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) createEntry(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Slug    string         `json:"slug"`
		Values  map[string]any `json:"values"`
		Publish bool           `json:"publish"`
		Reason  string         `json:"reason"`
	}
	if !decodeJSON(w, r, &body, `{"values": {"title": {"en": "Hello"}}, "slug": "hello", "publish": false, "reason": "…"}`) {
		return
	}
	v, err := s.Control.CreateEntry(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("key"),
		control.NewEntry{Slug: body.Slug, Values: body.Values, Publish: body.Publish, Reason: body.Reason})
	answer(w, http.StatusCreated, v, err)
}

// updateEntry merges "values" into the draft ("replace": true replaces
// them all); "version" is the entry's version the change was made on.
func (s *Server) updateEntry(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version int64          `json:"version"`
		Slug    *string        `json:"slug"`
		Values  map[string]any `json:"values"`
		Replace bool           `json:"replace"`
		Reason  string         `json:"reason"`
	}
	if !decodeJSON(w, r, &body, `{"version": 3, "values": {"title": {"de": "Hallo"}}, "reason": "…"}`) {
		return
	}
	v, err := s.Control.UpdateEntry(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("ref"),
		control.EntryChange{Version: body.Version, Slug: body.Slug, Values: body.Values, Replace: body.Replace, Reason: body.Reason})
	answer(w, http.StatusOK, v, err)
}

// stateBody is the body of the routes that change an entry's state; all
// of it is optional.
type stateBody struct {
	Version int64  `json:"version"`
	Reason  string `json:"reason"`
}

// readState reads an optional stateBody: an empty body is fine.
func readState(w http.ResponseWriter, r *http.Request) (stateBody, bool) {
	var b stateBody
	if r.ContentLength == 0 {
		return b, true
	}
	return b, decodeJSON(w, r, &b, `{"version": 3, "reason": "…"}`)
}

func (s *Server) publishEntry(w http.ResponseWriter, r *http.Request) {
	b, ok := readState(w, r)
	if !ok {
		return
	}
	v, err := s.Control.PublishEntry(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("ref"), b.Version, b.Reason)
	answer(w, http.StatusOK, v, err)
}

func (s *Server) unpublishEntry(w http.ResponseWriter, r *http.Request) {
	b, ok := readState(w, r)
	if !ok {
		return
	}
	v, err := s.Control.UnpublishEntry(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("ref"), b.Version, b.Reason)
	answer(w, http.StatusOK, v, err)
}

func (s *Server) archiveEntry(w http.ResponseWriter, r *http.Request) {
	b, ok := readState(w, r)
	if !ok {
		return
	}
	v, err := s.Control.ArchiveEntry(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("ref"), true, b.Version, b.Reason)
	answer(w, http.StatusOK, v, err)
}

func (s *Server) unarchiveEntry(w http.ResponseWriter, r *http.Request) {
	b, ok := readState(w, r)
	if !ok {
		return
	}
	v, err := s.Control.ArchiveEntry(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("ref"), false, b.Version, b.Reason)
	answer(w, http.StatusOK, v, err)
}

func (s *Server) deleteEntry(w http.ResponseWriter, r *http.Request) {
	b, ok := readState(w, r)
	if !ok {
		return
	}
	if err := s.Control.DeleteEntry(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("ref"), b.Reason); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) restoreEntry(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.RestoreEntry(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("ref"))
	answer(w, http.StatusOK, v, err)
}
