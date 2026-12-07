package api

import (
	"net/http"
	"strconv"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// Webhooks of a site (control.Webhook): {ref} is the site's id or key.
// The secret is answered only when a webhook is made and when it is
// replaced; of the extra headers only the names are ever answered.
func (s *Server) webhookRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sites/{ref}/webhooks", s.listWebhooks)
	mux.HandleFunc("POST /api/sites/{ref}/webhooks", s.createWebhook)
	mux.HandleFunc("GET /api/sites/{ref}/webhooks/{id}", s.getWebhook)
	mux.HandleFunc("PATCH /api/sites/{ref}/webhooks/{id}", s.updateWebhook)
	mux.HandleFunc("DELETE /api/sites/{ref}/webhooks/{id}", s.deleteWebhook)
	mux.HandleFunc("POST /api/sites/{ref}/webhooks/{id}/secret", s.rotateWebhookSecret)
	mux.HandleFunc("POST /api/sites/{ref}/webhooks/{id}/test", s.testWebhook)
	mux.HandleFunc("GET /api/sites/{ref}/webhooks/{id}/deliveries", s.listDeliveries)
	mux.HandleFunc("GET /api/sites/{ref}/webhooks/{id}/deliveries/{delivery}", s.getDelivery)
	mux.HandleFunc("POST /api/sites/{ref}/webhooks/{id}/deliveries/{delivery}/redeliver", s.redeliver)
}

func (s *Server) listWebhooks(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.Webhooks(r.Context(), actorOf(r), r.PathValue("ref"))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) getWebhook(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.Webhook(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id"))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string                  `json:"name"`
		URL     string                  `json:"url"`
		Events  []string                `json:"events"`
		Types   []string                `json:"types"`
		Enabled *bool                   `json:"enabled"`
		Headers []control.WebhookHeader `json:"headers"`
	}
	if !decodeJSON(w, r, &body, `{"name": "Rebuild the website", "url": "https://…", "events": ["entry.publish", "entry.unpublish", "entry.delete"], "types": [], "headers": [{"name": "Authorization", "value": "Bearer …"}]}`) {
		return
	}
	v, err := s.Control.CreateWebhook(r.Context(), actorOf(r), r.PathValue("ref"), control.NewWebhook{Name: body.Name, URL: body.URL,
		Events: body.Events, Types: body.Types, Enabled: body.Enabled, Headers: body.Headers})
	answer(w, http.StatusCreated, v, err)
}

func (s *Server) updateWebhook(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version int64                    `json:"version"`
		Name    *string                  `json:"name"`
		URL     *string                  `json:"url"`
		Events  *[]string                `json:"events"`
		Types   *[]string                `json:"types"`
		Enabled *bool                    `json:"enabled"`
		Headers *[]control.WebhookHeader `json:"headers"`
	}
	if !decodeJSON(w, r, &body, `{"version": 2, "name": "…", "url": "https://…", "events": ["entry.publish"], "types": ["post"], "enabled": true, "headers": [{"name": "Authorization"}]}`) {
		return
	}
	v, err := s.Control.UpdateWebhook(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id"), control.WebhookChange{
		Version: body.Version, Name: body.Name, URL: body.URL, Events: body.Events, Types: body.Types, Enabled: body.Enabled, Headers: body.Headers})
	answer(w, http.StatusOK, v, err)
}

func (s *Server) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	if err := s.Control.DeleteWebhook(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id")); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) rotateWebhookSecret(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.RotateWebhookSecret(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id"))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) testWebhook(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.TestWebhook(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id"))
	answer(w, http.StatusOK, v, err)
}

// listDeliveries takes ?limit= (1 to 50, default 50).
func (s *Server) listDeliveries(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	v, err := s.Control.WebhookDeliveries(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id"), limit)
	answer(w, http.StatusOK, v, err)
}

func (s *Server) getDelivery(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.WebhookDelivery(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id"), r.PathValue("delivery"))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) redeliver(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.RedeliverWebhook(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id"), r.PathValue("delivery"))
	answer(w, http.StatusOK, v, err)
}
