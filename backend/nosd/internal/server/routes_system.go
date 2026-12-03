package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/pkg/agentclient"

	"nos/backend/nosd/pkg/httpx"
)

// registerSystem serves system settings (/api/v1/system, /network, /telemetry); during setup the setup token is accepted too.
func (d *routeDeps) registerSystem(r chi.Router) {
	cfg := d.cfg
	// System configuration endpoints (outside auth for setup access)
	// During setup, these need to work without authentication
	systemConfigHandler := NewSystemConfigHandler(*Logger(cfg), agentclient.New(cfg.AgentSocket()))
	r.Route("/api/v1/system", func(sr chi.Router) {
		// Allow setup token authentication for system config during setup
		sr.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// During first-boot, always allow authenticated users; also allow setup token.
				// Only require normal auth after setup is complete.
				setupCompleteFile := filepath.Join(cfg.EtcDir, "nos", "setup-complete")

				// Check for normal session first (using same logic as adminRequired)
				uid, ok := signedInUID(r)

				if ok && uid != "" {
					// Signed in: reading is for everyone, changing the system
					// (hostname, time, network) is for admins, with the CSRF
					// token. (Any signed-in user could change them, and this
					// router is outside the CSRF-checked group.)
					if r.Method == http.MethodGet || r.Method == http.MethodHead {
						next.ServeHTTP(w, r)
						return
					}
					requireCSRF(d.adminRequired(next)).ServeHTTP(w, r)
					return
				}

				// No session, check if setup is complete
				if _, err := os.Stat(setupCompleteFile); err == nil {
					// Setup is complete, authentication is required
					httpx.WriteTypedError(w, http.StatusUnauthorized, "auth.required", "Authentication required. Please sign in.", 0)
					return
				}

				// Setup not complete: allow with setup token for CLI/tools
				authz := r.Header.Get("Authorization")
				if strings.HasPrefix(authz, "Bearer ") {
					tok := strings.TrimSpace(authz[7:])
					if claims, err := setupDecodeToken(cfg, tok); err == nil && claims["purpose"] == "setup" {
						next.ServeHTTP(w, r)
						return
					}
				}

				// Otherwise unauthorized
				httpx.WriteTypedError(w, http.StatusUnauthorized, "auth.required", "Authentication required.", 0)
			})
		})
		// Mount system info/services
		sys := NewSystemHandler()
		sr.Get("/info", sys.GetSystemInfo)
		sr.Get("/services", sys.GetServices)
		// Mount system config endpoints under their specific paths
		// Hostname
		sr.Get("/hostname", systemConfigHandler.GetHostname)
		sr.Post("/hostname", systemConfigHandler.SetHostname)
		// Timezone
		sr.Get("/timezone", systemConfigHandler.GetTimezone)
		sr.Post("/timezone", systemConfigHandler.SetTimezone)
		sr.Get("/timezones", systemConfigHandler.ListTimezones)
		// NTP
		sr.Get("/ntp", systemConfigHandler.GetNTP)
		sr.Post("/ntp", systemConfigHandler.SetNTP)
		// System metrics endpoint expected by FE; reuse system health
		sr.Get("/metrics", handleSystemHealth(cfg))
		// (Network interfaces and telemetry consent are /api/v1/network and
		// /api/v1/telemetry below; they were also served here, and every
		// route here a second time under /system/*/, which nothing called.)
	})

	// Network endpoints to match FE contract: /api/v1/network/interfaces
	r.Route("/api/v1/network", func(nr chi.Router) {
		// Reading needs a session; changing an interface needs an admin.
		nr.Use(requireAuth, requireCSRF)
		nr.Get("/interfaces", systemConfigHandler.ListInterfaces)
		nr.Get("/interfaces/{iface}", systemConfigHandler.GetInterface)
		nr.With(d.adminRequired).Post("/interfaces/{iface}", systemConfigHandler.ConfigureInterface)
		nr.Get("/pending", systemConfigHandler.PendingNetwork)
		nr.With(d.adminRequired).Post("/keep", systemConfigHandler.KeepNetwork)
		nr.With(d.adminRequired).Post("/revert", systemConfigHandler.RevertNetwork)
	})
	// Keeping an address change: no session, the page's one-time token is
	// the proof (network_confirm.go). The new address has no sign-in cookie.
	r.Post("/api/v1/network-confirm", systemConfigHandler.ConfirmNetwork)

	// Telemetry endpoints to match FE contract: /api/v1/telemetry/consent
	r.Route("/api/v1/telemetry", func(tr chi.Router) {
		tr.Use(requireAuth, requireCSRF)
		tr.Get("/consent", systemConfigHandler.GetTelemetryConsent)
		tr.With(d.adminRequired).Post("/consent", systemConfigHandler.SetTelemetryConsent)
	})

}
