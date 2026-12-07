package api

import (
	"net/http"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// Updates of OwnCMS itself: the running and the newest version, how this
// server updates, and starting an update. Only for people signed in with a
// password who administer all sites.
func (s *Server) updateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/updates", s.getUpdates)
	mux.HandleFunc("POST /api/updates", s.startUpdate)
	mux.HandleFunc("POST /api/updates/check", s.checkUpdates)
	mux.HandleFunc("PUT /api/updates/settings", s.updateSettings)
}

func (s *Server) getUpdates(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.Updates(r.Context(), actorOf(r))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) checkUpdates(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.CheckForUpdates(r.Context(), actorOf(r))
	answer(w, http.StatusOK, v, err)
}

// startUpdate hands the update to the update container or calls the
// deploy hook; 202: it runs on, GET /api/updates tells how it went.
func (s *Server) startUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version string `json:"version"`
	}
	if !decodeJSON(w, r, &body, `{"version": "1.2.3"}`) {
		return
	}
	v, err := s.Control.UpdateNow(r.Context(), actorOf(r), body.Version)
	answer(w, http.StatusAccepted, v, err)
}

// updateSettings changes what is given; a token left out stays, "" removes
// it.
func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Check     *bool   `json:"check"`
		Method    *string `json:"method"`
		HookURL   *string `json:"hook_url"`
		HookToken *string `json:"hook_token"`
	}
	if !decodeJSON(w, r, &body, `{"check": true, "method": "hook", "hook_url": "https://…", "hook_token": "…"}`) {
		return
	}
	v, err := s.Control.ChangeUpdateSettings(r.Context(), actorOf(r), control.UpdateSettingsChange{Check: body.Check, Method: body.Method,
		HookURL: body.HookURL, HookToken: body.HookToken})
	answer(w, http.StatusOK, v, err)
}
