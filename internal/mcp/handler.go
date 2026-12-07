// Package mcp is OwnCMS's endpoint for AI programs (Model Context
// Protocol) at /api/mcp: it authenticates requests with a person's access
// token, turns tool calls into calls to internal/control and the results
// back into tool output. Like the HTTP API it decides nothing about
// permissions; internal/control does, so an AI program can do exactly what
// its person can.
package mcp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// Path is where the endpoint is mounted.
const Path = "/api/mcp"

// maxRequestBytes bounds one request.
const maxRequestBytes = 4 << 20

const instructions = "OwnCMS is a content management system built for AI programs. These tools act with " +
	"the rights of the person whose access token is used, and every change is recorded with that token's name. " +
	"Content belongs to sites: start with whoami to see who you act as and list_sites to see where you may work. " +
	"Every content type has its own tools, create_<site>_<type> and update_<site>_<type>, whose input says exactly which fields it has."

// call is what the authentication step hands to a tool.
type call struct {
	actor control.Actor
}

type callKey struct{}

func callFrom(ctx context.Context) (call, bool) {
	c, ok := ctx.Value(callKey{}).(call)
	return c, ok
}

// Handler serves MCP at Path. Only access tokens are accepted
// (Authorization: Bearer ocm_...), never the session cookie, so a browser
// that is signed in to the administration cannot be made to use it.
func Handler(svc *control.Service) http.Handler {
	// A server for each request: the tools per content type depend on the
	// caller and on the content types as they are now (typed.go).
	getServer := func(r *http.Request) *sdk.Server {
		srv := sdk.NewServer(&sdk.Implementation{Name: "owncms", Title: "OwnCMS", Version: svc.Version()},
			&sdk.ServerOptions{Instructions: instructions})
		addFixedTools(srv, svc)
		if c, ok := callFrom(r.Context()); ok {
			addTypedTools(r.Context(), srv, svc, c)
		}
		return srv
	}
	// Stateless: every request carries its own token, so there is no
	// session to remember or to take over.
	sdkHandler := sdk.NewStreamableHTTPHandler(
		getServer,
		&sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxRequestBytes,
			// The protection against DNS rebinding refuses requests that
			// reach a loopback listener with another Host, which is every
			// request through a reverse proxy on the same machine. A
			// rebinding page cannot send the access token, which every
			// request needs, so it gains nothing.
			DisableLocalhostProtection: true},
	)
	// Cross-origin protection refuses browsers' cross-site requests
	// (programs that are not browsers send no Origin).
	return http.NewCrossOriginProtection().Handler(headers(authenticate(svc, sdkHandler)))
}

// addFixedTools registers the tools every caller has.
func addFixedTools(srv *sdk.Server, svc *control.Service) {
	addServerTools(srv, svc)
	addSiteTools(srv, svc)
	addTypeTools(srv, svc)
	addEntryTools(srv, svc)
	addRevisionTools(srv, svc)
	addKeyTools(srv, svc)
	addMediaTools(srv, svc)
	addWebhookTools(srv, svc)
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// authenticate resolves the bearer token to an actor and puts it in the
// request context, where the SDK passes it on to the tool handlers.
func authenticate(svc *control.Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		token = strings.TrimSpace(token)
		if !strings.EqualFold(scheme, "Bearer") || token == "" {
			unauthorized(w, `Bearer realm="owncms"`, `send an access token as "Authorization: Bearer `+control.TokenPrefix+`..."; make one in the administration under Access tokens`)
			return
		}
		actor, err := svc.TokenActor(r.Context(), token)
		if err != nil {
			if control.KindOf(err) == control.Unauthenticated {
				unauthorized(w, `Bearer realm="owncms", error="invalid_token"`, "the access token is not valid")
				return
			}
			slog.Error("mcp: access token lookup failed", "err", err)
			writeJSONError(w, http.StatusInternalServerError, "something went wrong on the server")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callKey{}, call{actor: actor})))
	})
}

func unauthorized(w http.ResponseWriter, challenge, msg string) {
	w.Header().Set("WWW-Authenticate", challenge)
	writeJSONError(w, http.StatusUnauthorized, msg)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
