package api

import (
	"net/http"
	"strconv"

	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/target"
)

// Backups (#15): places backups go to, their runs and the recovery key.
// Only for people signed in with a password who administer all sites;
// secrets are sent, never returned.
func (s *Server) backupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/backups", s.backupStatus)
	mux.HandleFunc("POST /api/backups/test", s.testBackupSettings)
	mux.HandleFunc("GET /api/backups/recovery-key", s.recoveryKey)
	mux.HandleFunc("POST /api/backups/recovery-key/confirm", s.confirmRecoveryKey)
	mux.HandleFunc("POST /api/backups/targets", s.addBackupTarget)
	mux.HandleFunc("GET /api/backups/targets/{id}", s.backupTarget)
	mux.HandleFunc("PATCH /api/backups/targets/{id}", s.updateBackupTarget)
	mux.HandleFunc("DELETE /api/backups/targets/{id}", s.removeBackupTarget)
	mux.HandleFunc("POST /api/backups/targets/{id}/run", s.runBackupNow)
	mux.HandleFunc("POST /api/backups/targets/{id}/test", s.testBackupTarget)
	mux.HandleFunc("GET /api/backups/targets/{id}/runs", s.backupRuns)
	mux.HandleFunc("GET /api/backups/targets/{id}/snapshots", s.backupSnapshots)
}

func (s *Server) backupStatus(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.BackupStatus(r.Context(), actorOf(r))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) testBackupSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Settings target.Settings `json:"settings"`
		Secrets  target.Secrets  `json:"secrets"`
	}
	if !decodeJSON(w, r, &body, `{"settings": {"kind": "local", "dir": "/srv/backups"}, "secrets": {}}`) {
		return
	}
	v, err := s.Control.TestBackupSettings(r.Context(), actorOf(r), body.Settings, body.Secrets)
	answer(w, http.StatusOK, v, err)
}

// recoveryKey answers {"recovery_key": "…"} while it was not confirmed.
func (s *Server) recoveryKey(w http.ResponseWriter, r *http.Request) {
	k, err := s.Control.RecoveryKey(r.Context(), actorOf(r))
	w.Header().Set("Cache-Control", "no-store")
	answer(w, http.StatusOK, map[string]string{"recovery_key": k}, err)
}

func (s *Server) confirmRecoveryKey(w http.ResponseWriter, r *http.Request) {
	if err := s.Control.ConfirmRecoveryKey(r.Context(), actorOf(r)); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) addBackupTarget(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      string                   `json:"name"`
		Settings  target.Settings          `json:"settings"`
		Secrets   target.Secrets           `json:"secrets"`
		Schedule  *control.BackupSchedule  `json:"schedule"`
		Retention *control.BackupRetention `json:"retention"`
	}
	if !decodeJSON(w, r, &body, `{"name": "…", "settings": {"kind": "s3", "endpoint": "https://…", "region": "…", "bucket": "…", "access_key_id": "…"}, "secrets": {"secret_access_key": "…"}, "schedule": {"times": ["03:00"]}, "retention": {"daily": 7, "weekly": 4, "monthly": 6}}`) {
		return
	}
	v, err := s.Control.AddBackupTarget(r.Context(), actorOf(r), control.NewBackupTarget{Name: body.Name, Settings: body.Settings,
		Secrets: body.Secrets, Schedule: body.Schedule, Retention: body.Retention})
	w.Header().Set("Cache-Control", "no-store")
	answer(w, http.StatusCreated, v, err)
}

func (s *Server) backupTarget(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.BackupTarget(r.Context(), actorOf(r), r.PathValue("id"))
	answer(w, http.StatusOK, v, err)
}

// updateBackupTarget changes what is given; secrets left empty stay as
// they are while the settings lead to the same place.
func (s *Server) updateBackupTarget(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      *string                  `json:"name"`
		Settings  *target.Settings         `json:"settings"`
		Secrets   target.Secrets           `json:"secrets"`
		Schedule  *control.BackupSchedule  `json:"schedule"`
		Retention *control.BackupRetention `json:"retention"`
	}
	if !decodeJSON(w, r, &body, `{"name": "…", "schedule": {"times": ["03:00"]}, "retention": {"daily": 7, "weekly": 4, "monthly": 6}}`) {
		return
	}
	v, err := s.Control.UpdateBackupTarget(r.Context(), actorOf(r), r.PathValue("id"), control.BackupTargetChange{Name: body.Name,
		Settings: body.Settings, Secrets: body.Secrets, Schedule: body.Schedule, Retention: body.Retention})
	answer(w, http.StatusOK, v, err)
}

func (s *Server) removeBackupTarget(w http.ResponseWriter, r *http.Request) {
	if err := s.Control.RemoveBackupTarget(r.Context(), actorOf(r), r.PathValue("id")); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) runBackupNow(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.RunBackupNow(r.Context(), actorOf(r), r.PathValue("id"))
	answer(w, http.StatusAccepted, v, err)
}

func (s *Server) testBackupTarget(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.TestBackupTarget(r.Context(), actorOf(r), r.PathValue("id"))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) backupRuns(w http.ResponseWriter, r *http.Request) {
	limit := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "limit must be a number")
			return
		}
		limit = n
	}
	v, err := s.Control.BackupRuns(r.Context(), actorOf(r), r.PathValue("id"), limit)
	answer(w, http.StatusOK, v, err)
}

func (s *Server) backupSnapshots(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.BackupSnapshots(r.Context(), actorOf(r), r.PathValue("id"))
	answer(w, http.StatusOK, v, err)
}
