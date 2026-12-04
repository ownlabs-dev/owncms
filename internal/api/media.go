package api

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/ownlabs-dev/owncms/internal/content"
	"github.com/ownlabs-dev/owncms/internal/control"
)

// Media of a site: {ref} is the site's id or key, {id} the medium's.
// Uploads are multipart/form-data with the file in "file" and alternative
// texts in "alt.<language>" (before the file), or JSON {"url": …} to fetch
// a file from a public address.
func (s *Server) mediaRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sites/{ref}/media", s.listMedia)
	mux.HandleFunc("POST /api/sites/{ref}/media", s.uploadMedium)
	mux.HandleFunc("GET /api/sites/{ref}/media/{id}", s.getMedium)
	mux.HandleFunc("PATCH /api/sites/{ref}/media/{id}", s.updateMedium)
	mux.HandleFunc("DELETE /api/sites/{ref}/media/{id}", s.deleteMedium)
	mux.HandleFunc("GET /api/sites/{ref}/media/{id}/file", s.mediumFile)
}

func (s *Server) listMedia(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	v, err := s.Control.Media(r.Context(), actorOf(r), r.PathValue("ref"), control.MediaQuery{Kind: q.Get("kind"), Limit: limit, Offset: offset})
	answer(w, http.StatusOK, v, err)
}

func (s *Server) getMedium(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.Medium(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id"))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) uploadMedium(w http.ResponseWriter, r *http.Request) {
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct == "application/json" {
		var body struct {
			URL  string            `json:"url"`
			Name string            `json:"name"`
			Alt  map[string]string `json:"alt"`
		}
		if !decodeJSON(w, r, &body, `{"url": "https://example.com/picture.jpg", "alt": {"en": "…"}}`) {
			return
		}
		v, err := s.Control.FetchMedium(r.Context(), actorOf(r), r.PathValue("ref"), body.URL, body.Name, body.Alt)
		answer(w, http.StatusCreated, v, err)
		return
	}
	if ct != "multipart/form-data" {
		writeError(w, http.StatusBadRequest, `upload the file as multipart/form-data in the field "file", or send JSON {"url": "…"}`)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.Control.MaxUpload()+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, `upload the file as multipart/form-data in the field "file"`)
		return
	}
	alt := map[string]string{}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, `the upload has no field "file"`)
			return
		}
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				writeError(w, http.StatusRequestEntityTooLarge, "the upload is too large")
				return
			}
			writeError(w, http.StatusBadRequest, "the upload could not be read")
			return
		}
		name := part.FormName()
		if lang, ok := strings.CutPrefix(name, "alt."); ok {
			b, err := io.ReadAll(io.LimitReader(part, 4<<10))
			if err != nil {
				writeError(w, http.StatusBadRequest, "the upload could not be read")
				return
			}
			alt[lang] = string(b)
			continue
		}
		if name != "file" {
			continue
		}
		v, err := s.Control.UploadMedium(r.Context(), actorOf(r), r.PathValue("ref"), control.NewMedium{Name: part.FileName(), Body: part, Alt: alt})
		answer(w, http.StatusCreated, v, err)
		return
	}
}

// updateMedium changes the name or alternative texts that are given;
// "version" is the medium's version the change was made on.
func (s *Server) updateMedium(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version int64             `json:"version"`
		Name    *string           `json:"name"`
		Alt     map[string]string `json:"alt"`
	}
	if !decodeJSON(w, r, &body, `{"version": 2, "name": "…", "alt": {"en": "…"}}`) {
		return
	}
	v, err := s.Control.UpdateMedium(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id"),
		control.MediumChange{Version: body.Version, Name: body.Name, Alt: body.Alt})
	answer(w, http.StatusOK, v, err)
}

func (s *Server) deleteMedium(w http.ResponseWriter, r *http.Request) {
	if err := s.Control.DeleteMedium(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id")); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// mediumFile delivers a medium's content to the administration, or a
// variant of an image (w, format) for previews.
func (s *Server) mediumFile(w http.ResponseWriter, r *http.Request) {
	v, ok := content.VariantOf(w, r)
	if !ok {
		return
	}
	c, err := s.Control.MediumFile(r.Context(), actorOf(r), r.PathValue("ref"), r.PathValue("id"), v)
	if err != nil {
		writeFailure(w, err)
		return
	}
	defer c.Body.Close()
	content.ServeMedium(w, r, c, false)
}
