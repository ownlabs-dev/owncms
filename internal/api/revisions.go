package api

import (
	"net/http"
	"strconv"
)

// Revisions of an entry: {ref} is the entry's id or "<type>/<slug>"
// escaped as one path segment, {n} a revision's number.
func (s *Server) revisionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sites/{site}/entries/{ref}/revisions", s.listRevisions)
	mux.HandleFunc("GET /api/sites/{site}/entries/{ref}/revisions/{n}", s.getRevision)
	mux.HandleFunc("GET /api/sites/{site}/entries/{ref}/diff", s.diffRevisions)
	mux.HandleFunc("POST /api/sites/{site}/entries/{ref}/revert", s.revertEntry)
}

// listRevisions: ?limit=, ?offset=; the newest first.
func (s *Server) listRevisions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	v, err := s.Control.Revisions(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("ref"), limit, offset)
	answer(w, http.StatusOK, v, err)
}

func (s *Server) getRevision(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.ParseInt(r.PathValue("n"), 10, 64)
	if err != nil || n <= 0 {
		writeError(w, http.StatusNotFound, "revisions are numbered from 1")
		return
	}
	v, err := s.Control.Revision(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("ref"), n)
	answer(w, http.StatusOK, v, err)
}

// diffRevisions: ?from= (default: the revision before to), ?to= (default:
// the newest).
func (s *Server) diffRevisions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
	to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
	v, err := s.Control.DiffRevisions(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("ref"), from, to)
	answer(w, http.StatusOK, v, err)
}

// revertEntry makes a revision's values the draft again:
// {"revision": 3, "version": 7, "reason": "…"}.
func (s *Server) revertEntry(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Revision int64  `json:"revision"`
		Version  int64  `json:"version"`
		Reason   string `json:"reason"`
	}
	if !decodeJSON(w, r, &body, `{"revision": 3, "version": 7, "reason": "…"}`) {
		return
	}
	v, err := s.Control.RevertEntry(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("ref"), body.Revision, body.Version, body.Reason)
	answer(w, http.StatusOK, v, err)
}
