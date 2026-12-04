package api

import (
	"net/http"
	"strconv"

	"github.com/ownlabs-dev/owncms/internal/control"
)

func (s *Server) sessionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/setup", s.setupState)
	mux.HandleFunc("POST /api/setup", s.setup)
	mux.HandleFunc("GET /api/session", s.session)
	mux.HandleFunc("POST /api/session", s.signIn)
	mux.HandleFunc("DELETE /api/session", s.signOut)
	mux.HandleFunc("PUT /api/session/password", s.changePassword)
	mux.HandleFunc("GET /api/activity", s.activity)
}

func (s *Server) credentials(r *http.Request, email, password string) control.Credentials {
	return control.Credentials{Email: email, Password: password, ClientIP: s.ClientIP(r), UserAgent: r.UserAgent()}
}

// setupState tells whether the first-run setup is needed.
func (s *Server) setupState(w http.ResponseWriter, r *http.Request) {
	needed, err := s.Control.SetupRequired(r.Context())
	answer(w, http.StatusOK, map[string]bool{"setup_required": needed}, err)
}

// setup creates the first admin with the setup code from the log and
// signs them in.
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code     string `json:"code"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body, `{"code": "…", "email": "…", "password": "…"}`) {
		return
	}
	u, secret, err := s.Control.Setup(r.Context(), body.Code, s.credentials(r, body.Email, body.Password))
	if err != nil {
		writeFailure(w, err)
		return
	}
	s.setSessionCookie(w, r, secret)
	writeJSON(w, http.StatusCreated, u)
}

// session tells whether setup is needed, who is signed in (user null:
// nobody) and the version.
func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	needed, err := s.Control.SetupRequired(r.Context())
	if err != nil {
		writeFailure(w, err)
		return
	}
	body := struct {
		SetupRequired bool          `json:"setup_required"`
		User          *control.User `json:"user"`
		Version       string        `json:"version"`
	}{SetupRequired: needed, Version: s.Control.Version()}
	if a := actorOf(r); a.Via != "" {
		me, err := s.Control.Me(r.Context(), a)
		if err != nil {
			writeFailure(w, err)
			return
		}
		body.User = &me
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body, `{"email": "…", "password": "…"}`) {
		return
	}
	u, secret, err := s.Control.SignIn(r.Context(), s.credentials(r, body.Email, body.Password))
	if err != nil {
		writeFailure(w, err)
		return
	}
	s.setSessionCookie(w, r, secret)
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.sessionCookieName(r)); err == nil {
		if err := s.Control.SignOut(r.Context(), c.Value); err != nil {
			writeFailure(w, err)
			return
		}
	}
	s.clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !decodeJSON(w, r, &body, `{"current": "…", "new": "…"}`) {
		return
	}
	if err := s.Control.ChangePassword(r.Context(), actorOf(r), body.Current, body.New); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// activity lists the newest entries of the activity log (?limit=, at most
// 500).
func (s *Server) activity(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	v, err := s.Control.Activities(r.Context(), actorOf(r), limit)
	answer(w, http.StatusOK, v, err)
}
