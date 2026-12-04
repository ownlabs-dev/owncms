package api

import (
	"net/http"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// Storages where media are kept: {id} is a storage's id, "local" the data
// directory. Only for people signed in with a password who administer all
// sites; secrets are sent, never returned.
func (s *Server) storageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/storages", s.listStorages)
	mux.HandleFunc("POST /api/storages", s.createStorage)
	mux.HandleFunc("PATCH /api/storages/{id}", s.updateStorage)
	mux.HandleFunc("DELETE /api/storages/{id}", s.deleteStorage)
	mux.HandleFunc("POST /api/storages/{id}/use", s.useStorage)
	mux.HandleFunc("POST /api/storages/{id}/check", s.checkStorage)
}

func (s *Server) listStorages(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.Storages(r.Context(), actorOf(r))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) createStorage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string                  `json:"name"`
		Settings control.StorageSettings `json:"settings"`
		Secrets  control.StorageSecrets  `json:"secrets"`
		Use      bool                    `json:"use"`
	}
	if !decodeJSON(w, r, &body, `{"name": "…", "settings": {"kind": "s3", "endpoint": "https://…", "region": "…", "bucket": "…", "access_key_id": "…"}, "secrets": {"secret_access_key": "…"}, "use": true}`) {
		return
	}
	v, err := s.Control.CreateStorage(r.Context(), actorOf(r), control.NewStorage{Name: body.Name, Settings: body.Settings, Secrets: body.Secrets, Use: body.Use})
	answer(w, http.StatusCreated, v, err)
}

// updateStorage changes what is given; secrets left empty stay as they
// are.
func (s *Server) updateStorage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version  int64                    `json:"version"`
		Name     *string                  `json:"name"`
		Settings *control.StorageSettings `json:"settings"`
		Secrets  control.StorageSecrets   `json:"secrets"`
	}
	if !decodeJSON(w, r, &body, `{"version": 2, "name": "…", "settings": {…}, "secrets": {"secret_access_key": "…"}}`) {
		return
	}
	v, err := s.Control.UpdateStorage(r.Context(), actorOf(r), r.PathValue("id"), control.StorageChange{Version: body.Version,
		Name: body.Name, Settings: body.Settings, Secrets: body.Secrets})
	answer(w, http.StatusOK, v, err)
}

func (s *Server) deleteStorage(w http.ResponseWriter, r *http.Request) {
	if err := s.Control.DeleteStorage(r.Context(), actorOf(r), r.PathValue("id")); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) useStorage(w http.ResponseWriter, r *http.Request) {
	if err := s.Control.UseStorage(r.Context(), actorOf(r), r.PathValue("id")); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// checkStorage answers {"ok": true} or the problem as an error.
func (s *Server) checkStorage(w http.ResponseWriter, r *http.Request) {
	err := s.Control.CheckStorage(r.Context(), actorOf(r), r.PathValue("id"))
	answer(w, http.StatusOK, map[string]bool{"ok": true}, err)
}
