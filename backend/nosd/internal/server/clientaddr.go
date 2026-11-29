package server

import (
	"net"
	"net/http"
	"strings"

	"nos/backend/nosd/internal/config"
)

// isLocalRequest reports whether r was made directly from this machine: the
// TCP peer is a loopback address and the request carries no proxy headers.
// Requests that come through Caddy also arrive from loopback, but Caddy always
// adds X-Forwarded-For, so they are not local.
func isLocalRequest(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return false
	}
	for _, h := range []string{"X-Forwarded-For", "X-Real-IP", "True-Client-IP", "Forwarded"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	return true
}

// clientIP returns the address used for rate limits, sessions and logs.
// nosd listens on loopback behind Caddy on the same machine, so a request
// from a loopback peer is trusted to carry the client's address in
// X-Forwarded-For (as are all requests when proxy trust is configured, for a
// proxy elsewhere). The last valid entry, the one the proxy appended, is
// used, so a client can't choose its own address. Without that, every
// visitor was 127.0.0.1 and shared one sign-in limit.
func clientIP(r *http.Request, cfg config.Config) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	if !cfg.TrustProxy && !RuntimeTrustProxy() && (peer == nil || !peer.IsLoopback()) {
		return host
	}
	parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		if p := strings.TrimSpace(parts[i]); net.ParseIP(p) != nil {
			return p
		}
	}
	return host
}
