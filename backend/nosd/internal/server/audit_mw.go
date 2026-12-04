package server

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"nos/backend/nosd/internal/audit"
	"nos/backend/nosd/pkg/httpx"
)

// auditNote lets a handler add what only it knows (the name a sign-in
// tried, a detail) to the request's audit entry.
type auditNote struct {
	Username string
	Detail   string
}

type ctxAuditKey struct{}

func auditNoteOf(r *http.Request) *auditNote {
	if n, ok := r.Context().Value(ctxAuditKey{}).(*auditNote); ok {
		return n
	}
	return &auditNote{}
}

// statusRecorder keeps the status a handler answered with.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

func isChange(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// auditVia says how an unsigned request counts: sign-in, setup and
// recovery are logged without a session; anything else without one isn't
// (a sync device's calls are the sync's, D-10).
func auditVia(path string) string {
	switch {
	case path == "/api/v1/auth/login":
		return "anonymous"
	case path == "/api/v1/setup/recover" || strings.HasPrefix(path, "/api/v1/recovery"):
		return "recovery"
	case strings.HasPrefix(path, "/api/v1/setup/"):
		return "setup"
	}
	return ""
}

// withAudit writes an audit entry for every change made with a session or
// an API token, and for every sign-in, setup and recovery request (D-10).
func (d *routeDeps) withAudit(mux *chi.Mux) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if d.audit == nil || !isChange(r.Method) || !strings.HasPrefix(r.URL.Path, "/api/v1/") || r.URL.Path == "/api/v1/auth/refresh" {
				next.ServeHTTP(w, r)
				return
			}
			uid, signed := signedInUID(r)
			via := auditVia(r.URL.Path)
			if !signed && via == "" {
				next.ServeHTTP(w, r)
				return
			}
			note := &auditNote{}
			rec := &statusRecorder{ResponseWriter: w}
			r = r.WithContext(context.WithValue(r.Context(), ctxAuditKey{}, note))
			next.ServeHTTP(rec, r)

			actor := audit.Actor{Via: via, IP: clientIP(r, d.cfg)}
			if signed && r.URL.Path != "/api/v1/auth/login" {
				actor.UID, actor.Via = uid, "session"
				if tok, ok := apiTokenOf(r); ok {
					actor.Via = "token:" + tok.ID
				}
				if u, err := d.users.FindByID(uid); err == nil {
					actor.Username = u.Username
				}
			}
			if note.Username != "" {
				actor.Username = note.Username
			}
			action, target := auditRoute(mux, r)
			if r.URL.Path == "/api/v1/auth/login" {
				action = "auth.login"
			}
			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			if action == "auth.login" && status == http.StatusUnauthorized && d.signins != nil {
				d.signins.failed(actor.IP, actor.Username)
			}
			if err := d.audit.Write(audit.Entry{
				Actor: actor, Action: action, Target: target, Status: status,
				Detail: note.Detail, RequestID: middleware.GetReqID(r.Context()),
			}); err != nil {
				Logger(d.cfg).Error().Err(err).Str("action", action).Msg("audit log write failed")
			}
		})
	}
}

// auditRoute names the request by its route in the table (a request refused
// before an inner router ran has only part of it) and its parameters.
func auditRoute(mux *chi.Mux, r *http.Request) (string, map[string]string) {
	rctx := chi.NewRouteContext()
	path := r.URL.RawPath
	if path == "" {
		path = r.URL.Path
	}
	if !mux.Match(rctx, r.Method, path) {
		return r.Method + " " + r.URL.Path, nil
	}
	var target map[string]string
	for i, k := range rctx.URLParams.Keys {
		if k == "*" || i >= len(rctx.URLParams.Values) || rctx.URLParams.Values[i] == "" {
			continue
		}
		if target == nil {
			target = map[string]string{}
		}
		target[k] = rctx.URLParams.Values[i]
	}
	return r.Method + " " + normalRoute(rctx.RoutePattern()), target
}

// normalRoute: "/api/v1/users/*/{id}/" -> "/api/v1/users/{id}".
func normalRoute(p string) string {
	p = strings.ReplaceAll(p, "/*/", "/")
	p = strings.TrimSuffix(p, "/*")
	if len(p) > 1 {
		p = strings.TrimSuffix(p, "/")
	}
	return p
}

// auditSettings is /var/lib/nos/audit/settings.json.
type auditSettings struct {
	RetentionDays int `json:"retention_days"`
}

func (d *routeDeps) auditSettingsPath() string {
	return filepath.Join(filepath.Dir(d.cfg.SessionsPath), "audit", "settings.json")
}

// newAuditLog opens the log with its saved retention.
func newAuditLog(sessionsPath string) *audit.Log {
	dir := filepath.Join(filepath.Dir(sessionsPath), "audit")
	l := audit.New(dir)
	var s auditSettings
	if b, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil && json.Unmarshal(b, &s) == nil && s.RetentionDays > 0 {
		_ = l.SetRetention(s.RetentionDays)
	}
	return l
}

// registerAudit serves the log to administrators with a session (no API
// token can reach it: it isn't in tokenAreas).
func (d *routeDeps) registerAudit(pr chi.Router) {
	pr.With(d.adminRequired).Get("/api/v1/audit", d.handleAuditList)
	pr.With(d.adminRequired).Get("/api/v1/audit/export", d.handleAuditExport)
	pr.With(d.adminRequired).Get("/api/v1/audit/verify", d.handleAuditVerify)
	pr.With(d.adminRequired).Get("/api/v1/audit/settings", d.handleAuditSettingsGet)
	pr.With(d.adminRequired).Put("/api/v1/audit/settings", d.handleAuditSettingsPut)
}

func auditQuery(r *http.Request, defLimit int) audit.Query {
	q := audit.Query{Text: strings.TrimSpace(r.URL.Query().Get("q")), Limit: defLimit}
	if v, err := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64); err == nil && v > 0 {
		q.Before = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v <= 1000 {
		q.Limit = v
	}
	if v, err := time.Parse(time.RFC3339, r.URL.Query().Get("since")); err == nil {
		q.Since = v
	}
	return q
}

// auditEntryList is the matching audit entries, newest first.
type auditEntryList struct {
	Entries []audit.Entry `json:"entries"`
}

// auditVerifyResult says whether the audit log's hash chain holds, over how
// many entries, and where it breaks (null when it holds).
type auditVerifyResult struct {
	OK      bool          `json:"ok"`
	Entries int           `json:"entries"`
	Broken  *audit.Broken `json:"broken"`
}

func (d *routeDeps) handleAuditList(w http.ResponseWriter, r *http.Request) {
	entries, err := d.audit.Find(auditQuery(r, 100))
	if err != nil {
		httpx.WriteTypedError(w, http.StatusInternalServerError, "audit.read_failed", "Could not read the audit log", 0)
		return
	}
	if entries == nil {
		entries = []audit.Entry{}
	}
	writeJSON(w, auditEntryList{Entries: entries})
}

// handleAuditExport sends the matching entries, oldest first, as JSON lines
// (with their hashes, so the chain can be checked) or CSV.
func (d *routeDeps) handleAuditExport(w http.ResponseWriter, r *http.Request) {
	entries, err := d.audit.Find(auditQuery(r, 0))
	if err != nil {
		httpx.WriteTypedError(w, http.StatusInternalServerError, "audit.read_failed", "Could not read the audit log", 0)
		return
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	if r.URL.Query().Get("format") == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="nos-audit-`+stamp+`.csv"`)
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"seq", "time", "user", "via", "ip", "action", "target", "status", "outcome", "detail"})
		for i := len(entries) - 1; i >= 0; i-- {
			e := entries[i]
			var target []string
			for k, v := range e.Target {
				target = append(target, k+"="+v)
			}
			_ = cw.Write([]string{strconv.FormatInt(e.Seq, 10), e.Time.Format(time.RFC3339), e.Actor.Username, e.Actor.Via, e.Actor.IP,
				e.Action, strings.Join(target, " "), strconv.Itoa(e.Status), e.Outcome, csvSafe(e.Detail)})
		}
		cw.Flush()
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", `attachment; filename="nos-audit-`+stamp+`.jsonl"`)
	enc := json.NewEncoder(w)
	for i := len(entries) - 1; i >= 0; i-- {
		_ = enc.Encode(entries[i])
	}
}

// csvSafe keeps a cell from being read as a formula by a spreadsheet.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func (d *routeDeps) handleAuditVerify(w http.ResponseWriter, r *http.Request) {
	broken, n, err := d.audit.Verify()
	if err != nil {
		httpx.WriteTypedError(w, http.StatusInternalServerError, "audit.read_failed", "Could not read the audit log", 0)
		return
	}
	writeJSON(w, auditVerifyResult{OK: broken == nil, Entries: n, Broken: broken})
}

func (d *routeDeps) handleAuditSettingsGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, auditSettings{RetentionDays: d.audit.Retention()})
}

func (d *routeDeps) handleAuditSettingsPut(w http.ResponseWriter, r *http.Request) {
	var s auditSettings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&s); err != nil {
		httpx.WriteTypedError(w, http.StatusBadRequest, "audit.invalid", "Invalid request", 0)
		return
	}
	if err := d.audit.SetRetention(s.RetentionDays); err != nil {
		httpx.WriteTypedError(w, http.StatusBadRequest, "audit.invalid", err.Error(), 0)
		return
	}
	b, _ := json.Marshal(s)
	if err := os.WriteFile(d.auditSettingsPath(), b, 0o600); err != nil {
		httpx.WriteTypedError(w, http.StatusInternalServerError, "audit.save_failed", "Could not save the setting", 0)
		return
	}
	note := auditNoteOf(r)
	note.Detail = "retention " + strconv.Itoa(s.RetentionDays) + " days"
	writeJSON(w, s)
}
