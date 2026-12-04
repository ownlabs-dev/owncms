// Package webui serves the web interface: the administration, a
// single-page app under /admin/ (dist/admin/index.html) with its files
// below /assets/. "/" leads to it. The built app is only embedded with the
// "webui" build tag, so plain `go build` and `go test` work without running
// the web build first.
//
// OwnCMS is headless for now: the sites themselves are built elsewhere and
// read the content through the API. When OwnCMS renders sites itself, they
// get their own handler, not this one.
package webui

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

const (
	adminIndexFile = "admin/index.html" // the administration
	// AdminPath is where the administration is served.
	AdminPath = "/admin"
)

// reserved are path prefixes other handlers answer (the API, the endpoint
// for AI programs, the content API). Should a request for one of them
// reach this handler anyway, it gets 404 and never the app's page, so a
// mistyped API address doesn't answer with HTML.
var reserved = []string{"/api", "/content", "/.well-known", "/mcp", "/oauth"}

// isReserved tells whether p is one of the reserved prefixes or below one.
func isReserved(p string) bool {
	for _, r := range reserved {
		if p == r || strings.HasPrefix(p, r+"/") {
			return true
		}
	}
	return false
}

// isAdmin tells whether p belongs to the administration.
func isAdmin(p string) bool {
	return p == AdminPath || strings.HasPrefix(p, AdminPath+"/")
}

// ContentSecurityPolicy is sent with every answer of the web interface.
// Scripts and style sheets only come from OwnCMS itself; index.html has no
// inline script.
const ContentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; " +
	"img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// placeholder is the page while no web interface is built in.
const placeholder = "OwnCMS is running. The web interface is not included in this build; the API is available under /api.\n"

// Handler serves fsys: existing files as they are, every other address
// below /admin gets admin/index.html (so deep links survive a reload) and
// "/" redirects to /admin/. Reserved paths are never answered here. A nil
// fsys, or one without admin/index.html, means no app is built in: "/"
// answers a short note.
func Handler(fsys fs.FS) http.Handler {
	if fsys != nil && !isFile(fsys, adminIndexFile) {
		fsys = nil
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", ContentSecurityPolicy)

		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if isReserved(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		if fsys == nil {
			if r.URL.Path != "/" {
				http.NotFound(w, r)
				return
			}
			h.Set("Content-Type", "text/plain; charset=utf-8")
			h.Set("Cache-Control", "no-cache")
			io.WriteString(w, placeholder)
			return
		}
		clean := path.Clean("/" + r.URL.Path)
		if clean == "/" {
			http.Redirect(w, r, AdminPath+"/", http.StatusFound)
			return
		}
		name := strings.TrimPrefix(clean, "/")
		if !isFile(fsys, name) {
			// A script or style sheet that is gone (an older page after an
			// update) is not a page: no app in its place.
			if strings.HasPrefix(name, "assets/") || !isAdmin(clean) {
				http.NotFound(w, r)
				return
			}
			name = adminIndexFile
		}
		switch {
		case name == adminIndexFile:
			h.Set("Cache-Control", "no-cache")
		case strings.HasPrefix(name, "assets/"):
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		serveFile(w, r, fsys, name)
	})
}

func isFile(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && info.Mode().IsRegular()
}

func serveFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, name string) {
	f, err := fsys.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		// Not seekable (some fs.FS implementations): read it into memory.
		b, err := io.ReadAll(f)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		rs = bytes.NewReader(b)
	}
	// ServeContent sets the content type from the extension and handles HEAD
	// and conditional requests; it never lists directories.
	http.ServeContent(w, r, name, time.Time{}, rs)
}
