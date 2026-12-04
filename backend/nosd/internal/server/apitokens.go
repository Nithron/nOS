package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/internal/apitokens"
	"nos/backend/nosd/pkg/httpx"
)

// ctxAPITokenKey marks a request authenticated by an API token.
type ctxAPITokenKey struct{}

func apiTokenOf(r *http.Request) (apitokens.Token, bool) {
	t, ok := r.Context().Value(ctxAPITokenKey{}).(apitokens.Token)
	return t, ok
}

// tokenAreas are the routes an API token can reach, by path prefix (the
// longest one wins), and the area of its scope. Any other route is closed
// to tokens: sign-in, users, tokens, setup, network, updates, recovery,
// support and the rest of the system settings (decision D-8).
var tokenAreas = []struct{ prefix, area string }{
	{"/api/v1/shares", "shares"},
	{"/api/v1/smb", "shares"},
	{"/api/v1/pools", "pools"},
	{"/api/v1/pools/{id}/snapshots", "snapshots"},
	{"/api/v1/storage", "pools"},
	{"/api/v1/disks", "pools"},
	{"/api/v1/devices", "pools"},
	{"/api/v1/smart", "pools"},
	{"/api/v1/scrub", "pools"},
	{"/api/v1/balance", "pools"},
	{"/api/v1/backup", "backups"},
	{"/api/v1/apps", "apps"},
	{"/api/v1/health", "system"},
	{"/api/v1/dashboard", "system"},
	{"/api/v1/metrics", "system"},
	{"/api/v1/monitor", "system"},
	{"/api/v1/events", "system"},
	{"/api/v1/system/info", "system"},
	{"/api/v1/system/services", "system"},
	{"/api/v1/system/metrics", "system"},
}

// tokenScopeFor is the scope a token needs for a route ("" if no token may
// call it): <area>:read for GET and HEAD, <area>:write for the rest.
func tokenScopeFor(method, pattern string) string {
	area, best := "", -1
	for _, a := range tokenAreas {
		if (pattern == a.prefix || strings.HasPrefix(pattern, a.prefix+"/")) && len(a.prefix) > best {
			area, best = a.area, len(a.prefix)
		}
	}
	if area == "" {
		return ""
	}
	if method == http.MethodGet || method == http.MethodHead {
		return area + ":read"
	}
	return area + ":write"
}

// routePattern is the route chi would pick for r ("" if none).
func routePattern(mux *chi.Mux, r *http.Request) string {
	rctx := chi.NewRouteContext()
	if !mux.Match(rctx, r.Method, r.URL.Path) {
		return ""
	}
	return strings.ReplaceAll(rctx.RoutePattern(), "/*/", "/")
}

// withAPIToken signs in a request that carries an API token (Authorization:
// Bearer nos_at_...) as the administrator who made it, for the routes its
// scopes allow. A session, a device token or the setup token are left to
// their own checks.
func (d *routeDeps) withAPIToken(mux *chi.Mux) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			value, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			value = strings.TrimSpace(value)
			if !ok || !strings.HasPrefix(value, apitokens.Prefix) || d.tokens == nil {
				next.ServeHTTP(w, r)
				return
			}
			if _, signed := signedInUID(r); signed {
				next.ServeHTTP(w, r)
				return
			}
			// An encoded slash makes chi route the raw path while Match reads
			// the decoded one (a%2fsnapshots looked like the snapshots route
			// and reached the pool's); no API path needs one.
			if r.URL.RawPath != "" {
				httpx.WriteTypedError(w, http.StatusBadRequest, "token.path", "Encoded characters in the path are not accepted with an API token", 0)
				return
			}
			tok, err := d.tokens.Verify(value, clientIP(r, d.cfg))
			if err != nil {
				httpx.WriteTypedError(w, http.StatusUnauthorized, "token.invalid", "Invalid or expired API token", 0)
				return
			}
			scope := tokenScopeFor(r.Method, routePattern(mux, r))
			if scope == "" || !tok.Has(scope) {
				msg := "This API token can't call this route"
				if scope != "" {
					msg = "This API token lacks the " + scope + " scope"
				}
				httpx.WriteTypedError(w, http.StatusForbidden, "token.scope", msg, 0)
				return
			}
			// The token acts as its maker while they are an administrator.
			u, err := d.users.FindByID(tok.OwnerUID)
			if err != nil || !hasRole(u.Roles, "admin") {
				httpx.WriteTypedError(w, http.StatusUnauthorized, "token.owner", "The administrator who made this token no longer is one", 0)
				return
			}
			r.Header.Set("X-UID", tok.OwnerUID)
			r.Header.Del("X-SID")
			ctx := context.WithValue(r.Context(), ctxSessionKey{}, signedIn{UID: tok.OwnerUID, SID: "apitoken:" + tok.ID})
			ctx = context.WithValue(ctx, ctxUserID, tok.OwnerUID)
			ctx = context.WithValue(ctx, ctxAPITokenKey{}, tok)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// tokenList is GET /api/v1/tokens: the tokens (without their values) and
// the areas a scope can name.
type tokenList struct {
	Tokens []apitokens.Token `json:"tokens"`
	Areas  []string          `json:"areas"`
}

// tokenCreateRequest is a new token: its name, scopes and lifetime.
type tokenCreateRequest struct {
	Name    string   `json:"name"`
	Scopes  []string `json:"scopes"`
	Expires string   `json:"expires"`
}

// tokenCreated is a new token and its value, shown once.
type tokenCreated struct {
	Token apitokens.Token `json:"token"`
	Value string          `json:"value"`
}

// registerAPITokens serves /api/v1/tokens to administrators with a session
// (no token can reach it; see tokenAreas).
func (d *routeDeps) registerAPITokens(pr chi.Router) {
	pr.With(d.adminRequired).Get("/api/v1/tokens", d.handleListTokens)
	pr.With(d.adminRequired).Post("/api/v1/tokens", d.handleCreateToken)
	pr.With(d.adminRequired).Delete("/api/v1/tokens/{id}", d.handleRevokeToken)
}

func (d *routeDeps) handleListTokens(w http.ResponseWriter, r *http.Request) {
	ts, err := d.tokens.List()
	if err != nil {
		httpx.WriteTypedError(w, http.StatusInternalServerError, "token.read_failed", "Could not read the API tokens", 0)
		return
	}
	out := make([]apitokens.Token, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.Public())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	writeJSON(w, tokenList{Tokens: out, Areas: apitokens.Areas})
}

func (d *routeDeps) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	var body tokenCreateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		httpx.WriteTypedError(w, http.StatusBadRequest, "token.invalid_request", "Invalid request", 0)
		return
	}
	uid, _ := signedInUID(r)
	tok, value, err := d.tokens.Create(body.Name, body.Scopes, body.Expires, uid)
	if err != nil {
		httpx.WriteTypedError(w, http.StatusBadRequest, "token.invalid_request", err.Error(), 0)
		return
	}
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, tokenCreated{Token: tok.Public(), Value: value})
}

func (d *routeDeps) handleRevokeToken(w http.ResponseWriter, r *http.Request) {
	err := d.tokens.Revoke(chi.URLParam(r, "id"))
	switch {
	case errors.Is(err, apitokens.ErrNotFound):
		httpx.WriteTypedError(w, http.StatusNotFound, "token.not_found", "No such API token", 0)
	case err != nil:
		httpx.WriteTypedError(w, http.StatusInternalServerError, "token.revoke_failed", "Could not revoke the token", 0)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
