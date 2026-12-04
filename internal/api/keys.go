package api

import (
	"net/http"
)

// Keys of a site for its read API (control.ContentKey): {ref} is the
// site's id or key.
func (s *Server) keyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sites/{ref}/keys", s.listKeys)
	mux.HandleFunc("POST /api/sites/{ref}/keys", s.createKey)
	mux.HandleFunc("DELETE /api/sites/{ref}/keys/{id}", s.deleteKey)
}

func (s *Server) listKeys(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.ContentKeys(r.Context(), actorOf(r), r.PathValue("ref"))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) createKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	if !decodeJSON(w, r, &body, `{"name": "Website", "kind": "read"}`) {
		return
	}
	v, err := s.Control.CreateContentKey(r.Context(), actorOf(r), r.PathValue("ref"), body.Name, body.Kind)
	answer(w, http.StatusCreated, v, err)
}

func (s *Server) deleteKey(w http.ResponseWriter, r *http.Request) {
	if err := s.Control.DeleteContentKey(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id")); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
