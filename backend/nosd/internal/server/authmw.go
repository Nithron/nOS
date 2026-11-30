package server

import (
	"crypto/subtle"
	"net/http"

	"nos/backend/nosd/pkg/httpx"
)

type ctxKey string

const (
	ctxUserID ctxKey = "uid"
)

// requireAuth answers 401 unless the request has an active session.
func requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := signedInUID(r); !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireCSRF answers 403 when a cookie-signed request lacks the CSRF token:
// the session is fine, and 401 made clients refresh it and retry (pre-v1
// #39).
func requireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		// An API token comes in a header no other site can make a browser
		// send; there is no cookie to protect.
		if _, ok := apiTokenOf(r); ok {
			next.ServeHTTP(w, r)
			return
		}
		ck, err := r.Cookie(cookieCSRF)
		if err != nil || ck.Value == "" {
			httpx.WriteTypedError(w, http.StatusForbidden, "auth.csrf.missing", "Missing CSRF token", 0)
			return
		}
		// An empty token never matches (every token used to be empty).
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(ck.Value)) != 1 {
			httpx.WriteTypedError(w, http.StatusForbidden, "auth.csrf.invalid", "Invalid CSRF token", 0)
			return
		}
		next.ServeHTTP(w, r)
	})
}
