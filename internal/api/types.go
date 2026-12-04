package api

import (
	"encoding/json"
	"net/http"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// Content types of a site: {site} is the site's id or key, {key} the
// content type's key.
func (s *Server) typeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sites/{site}/types", s.listTypes)
	mux.HandleFunc("POST /api/sites/{site}/types", s.createType)
	mux.HandleFunc("GET /api/sites/{site}/types/{key}", s.getType)
	mux.HandleFunc("GET /api/sites/{site}/types/{key}/entry-schema", s.entrySchema)
	mux.HandleFunc("PATCH /api/sites/{site}/types/{key}", s.updateType)
	mux.HandleFunc("DELETE /api/sites/{site}/types/{key}", s.deleteType)
}

func (s *Server) listTypes(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.ContentTypes(r.Context(), actorOf(r), r.PathValue("site"))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) getType(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.ContentType(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("key"))
	answer(w, http.StatusOK, v, err)
}

// entrySchema answers the JSON Schema of an entry's values.
func (s *Server) entrySchema(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.EntrySchema(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("key"))
	answer(w, http.StatusOK, v, err)
}

const typeExample = `{"key": "post", "name": "Blog post", "description": "…", "schema": {"fields": [{"key": "title", "kind": "text", "required": true, "translatable": true}]}}`

func (s *Server) createType(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key         string          `json:"key"`
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Schema      json.RawMessage `json:"schema"`
	}
	if !decodeJSON(w, r, &body, typeExample) {
		return
	}
	v, err := s.Control.CreateContentType(r.Context(), actorOf(r), r.PathValue("site"), control.NewContentType{
		Key: body.Key, Name: body.Name, Description: body.Description, Schema: body.Schema})
	answer(w, http.StatusCreated, v, err)
}

// updateType changes the fields that are given; "version" is the content
// type's version the change was made on (0 or left out: whatever is
// current). The key never changes.
func (s *Server) updateType(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version     int64           `json:"version"`
		Name        *string         `json:"name"`
		Description *string         `json:"description"`
		Schema      json.RawMessage `json:"schema"`
		Confirm     bool            `json:"confirm"`
	}
	if !decodeJSON(w, r, &body, `{"version": 3, "name": "…", "schema": {"fields": […]}, "confirm": false}`) {
		return
	}
	v, err := s.Control.UpdateContentType(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("key"), control.ContentTypeChange{
		Version: body.Version, Name: body.Name, Description: body.Description, Schema: body.Schema, Confirm: body.Confirm})
	answer(w, http.StatusOK, v, err)
}

// deleteType needs {"confirm": "<the content type's name or key>"}.
func (s *Server) deleteType(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm string `json:"confirm"`
	}
	if !decodeJSON(w, r, &body, `{"confirm": "<the content type's name>"}`) {
		return
	}
	if err := s.Control.DeleteContentType(r.Context(), actorOf(r), r.PathValue("site"), r.PathValue("key"), body.Confirm); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
