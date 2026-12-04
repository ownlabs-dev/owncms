package api

import (
	"net/http"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// Sites: {ref} is a site's id or key.
func (s *Server) siteRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sites", s.listSites)
	mux.HandleFunc("POST /api/sites", s.createSite)
	mux.HandleFunc("GET /api/sites/{ref}", s.getSite)
	mux.HandleFunc("PATCH /api/sites/{ref}", s.updateSite)
	mux.HandleFunc("DELETE /api/sites/{ref}", s.deleteSite)
}

func (s *Server) listSites(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.Sites(r.Context(), actorOf(r))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) getSite(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.Site(r.Context(), actorOf(r), r.PathValue("ref"))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) createSite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key             string   `json:"key"`
		Name            string   `json:"name"`
		Languages       []string `json:"languages"`
		DefaultLanguage string   `json:"default_language"`
		Public          *bool    `json:"public"`
	}
	if !decodeJSON(w, r, &body, `{"name": "…", "key": "…", "languages": ["en", "de"], "default_language": "en", "public": true}`) {
		return
	}
	v, err := s.Control.CreateSite(r.Context(), actorOf(r), control.NewSite{Key: body.Key, Name: body.Name,
		Languages: body.Languages, DefaultLanguage: body.DefaultLanguage, Public: body.Public})
	answer(w, http.StatusCreated, v, err)
}

// updateSite changes the fields that are given; "version" is the site's
// version the change was made on (0 or left out: whatever is current).
func (s *Server) updateSite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version         int64     `json:"version"`
		Key             *string   `json:"key"`
		Name            *string   `json:"name"`
		Languages       *[]string `json:"languages"`
		DefaultLanguage *string   `json:"default_language"`
		Public          *bool     `json:"public"`
		KeepRevisions   *int      `json:"keep_revisions"`
	}
	if !decodeJSON(w, r, &body, `{"version": 3, "name": "…", "languages": ["en", "de"], "default_language": "en", "public": false, "keep_revisions": 0}`) {
		return
	}
	v, err := s.Control.UpdateSite(r.Context(), actorOf(r), r.PathValue("ref"), control.SiteChange{Version: body.Version,
		Key: body.Key, Name: body.Name, Languages: body.Languages, DefaultLanguage: body.DefaultLanguage, Public: body.Public,
		KeepRevisions: body.KeepRevisions})
	answer(w, http.StatusOK, v, err)
}

// deleteSite needs {"confirm": "<the site's name or key>"}.
func (s *Server) deleteSite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm string `json:"confirm"`
	}
	if !decodeJSON(w, r, &body, `{"confirm": "<the site's name>"}`) {
		return
	}
	if err := s.Control.DeleteSite(r.Context(), actorOf(r), r.PathValue("ref"), body.Confirm); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
