package api

import (
	"net/http"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// People who sign in to the administration: managed only by admins of all
// sites with a password session. There are no MCP tools for this.
func (s *Server) peopleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/people", s.listPeople)
	mux.HandleFunc("POST /api/people", s.addPerson)
	mux.HandleFunc("PUT /api/people/{id}/access", s.setPersonAccess)
	mux.HandleFunc("PUT /api/people/{id}/password", s.setPersonPassword)
	mux.HandleFunc("DELETE /api/people/{id}", s.removePerson)
}

// accessBody is a person's role and sites: all of them ("all_sites", the
// default when no sites are given) or the sites by id or key.
type accessBody struct {
	Role     string   `json:"role"`
	AllSites *bool    `json:"all_sites"`
	Sites    []string `json:"sites"`
}

func (b accessBody) access() control.Access {
	all := b.Sites == nil
	if b.AllSites != nil {
		all = *b.AllSites
	}
	return control.Access{Role: b.Role, AllSites: all, Sites: b.Sites}
}

func (s *Server) listPeople(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.People(r.Context(), actorOf(r))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) addPerson(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		accessBody
	}
	if !decodeJSON(w, r, &body, `{"email": "…", "password": "…", "role": "editor", "all_sites": false, "sites": ["blog"]}`) {
		return
	}
	v, err := s.Control.AddPerson(r.Context(), actorOf(r), body.Email, body.Password, body.access())
	answer(w, http.StatusCreated, v, err)
}

func (s *Server) setPersonAccess(w http.ResponseWriter, r *http.Request) {
	var body accessBody
	if !decodeJSON(w, r, &body, `{"role": "admin", "all_sites": true}`) {
		return
	}
	v, err := s.Control.SetPersonAccess(r.Context(), actorOf(r), r.PathValue("id"), body.access())
	answer(w, http.StatusOK, v, err)
}

func (s *Server) setPersonPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body, `{"password": "…"}`) {
		return
	}
	if err := s.Control.SetPersonPassword(r.Context(), actorOf(r), r.PathValue("id"), body.Password); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) removePerson(w http.ResponseWriter, r *http.Request) {
	if err := s.Control.RemovePerson(r.Context(), actorOf(r), r.PathValue("id")); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
