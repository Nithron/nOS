package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"errors"
	pwhash "nos/backend/nosd/internal/auth/hash"
	"nos/backend/nosd/internal/auth/session"
	userstore "nos/backend/nosd/internal/auth/store"

	"nos/backend/nosd/pkg/httpx"
)

// registerAuth serves sign-in, refresh, sign-out and session management.
// loginIPFactor: one client address may fail this many times the per-account
// limit across all accounts (a household behind one address has several users).
const loginIPFactor = 4

// loginRequest is a sign-in: the password, and the second factor when the
// user has one.
type loginRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	Code       string `json:"code"`
	RememberMe bool   `json:"rememberMe"`
}

// sessionUser is the signed-in user in GET /auth/session.
type sessionUser struct {
	ID       string   `json:"id"`
	Username string   `json:"username"`
	Roles    []string `json:"roles"`
	IsAdmin  bool     `json:"isAdmin"`
}

// sessionInfo is GET /auth/session: who is signed in, and until when the
// access token holds.
type sessionInfo struct {
	User      sessionUser `json:"user"`
	ExpiresAt string      `json:"expiresAt"`
}

// sessionView is one of the user's sessions in GET /auth/sessions.
type sessionView struct {
	SID        string    `json:"sid"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
	IPPrefix   string    `json:"ipPrefix"`
	UserAgent  string    `json:"userAgent"`
	Current    bool      `json:"current"`
}

// sessionRevokeRequest names the sessions to end: "current", "all", or
// "sid" with the session's id.
type sessionRevokeRequest struct {
	Scope string `json:"scope"`
	SID   string `json:"sid"`
}

// meUser is the signed-in user in GET /auth/me.
type meUser struct {
	ID       string   `json:"id"`
	Username string   `json:"username"`
	Roles    []string `json:"roles"`
}

// meResponse is GET /auth/me.
type meResponse struct {
	User meUser `json:"user"`
}

func (d *routeDeps) registerAuth(r chi.Router) {
	cfg := d.cfg
	users := d.users
	rlStore := d.rlStore
	mgr := d.mgr
	// (Removed legacy unversioned first-admin handler; canonical handler is under /api/v1/setup in the block above.)

	// Auth (legacy + new store integration)

	r.Post("/api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var body loginRequest
		_ = json.NewDecoder(r.Body).Decode(&body)
		uname := strings.TrimSpace(body.Username)
		pass := body.Password
		auditNoteOf(r).Username = uname

		// Failed sign-ins are limited per client address, and per client
		// and username (one client may guess one account's password only
		// RateLoginPer15m times per window). Only failures count: signing in
		// costs nothing, and a success clears that client's count for the
		// account. There is no limit per username alone: anyone could use
		// it to lock everyone out of an account (the account itself locks
		// after 10 failures, below).
		ip := clientIP(r, cfg)
		loginWin := time.Duration(cfg.RateLoginWindowSec) * time.Second
		if loginWin <= 0 {
			loginWin = 15 * time.Minute
		}
		ipKey := "login:ip:" + ip
		ipUserKey := "login:ipuser:" + ip + ":" + strings.ToLower(uname)
		blockedIP, resetIP := rlStore.Blocked(ipKey, cfg.RateLoginPer15m*loginIPFactor, loginWin)
		blockedUser, resetUser := rlStore.Blocked(ipUserKey, cfg.RateLoginPer15m, loginWin)
		if blockedIP || blockedUser {
			retry := resetIP
			if blockedUser && (!blockedIP || resetUser.After(retry)) {
				retry = resetUser
			}
			wait := max(int(time.Until(retry).Seconds()+0.999), 1)
			Logger(cfg).Warn().Str("event", "rate.limited").Str("key", "login").Str("ip", ip).Int("limit", cfg.RateLoginPer15m).Time("resetAt", retry).Msg("")
			httpx.WriteTypedError(w, http.StatusTooManyRequests, "rate.limited", "Too many failed sign-in attempts. Try again later.", wait)
			return
		}
		loginFailed := func() {
			rlStore.Fail(ipKey, loginWin)
			rlStore.Fail(ipUserKey, loginWin)
		}

		// During setup, allow login if admin exists (needed for steps 4-7)
		// Only block login if no admin exists yet
		us, _ := userstore.New(cfg.UsersPath)
		if us != nil && !us.HasAdmin() {
			// No admin yet, cannot login
			httpx.WriteTypedError(w, http.StatusForbidden, "setup.required", "System setup required. Please create an admin account first.", 0)
			return
		}
		u, err := users.FindByUsername(uname)
		if err != nil {
			verifyPassword(dummyHash(), pass) // as long as a wrong password
			loginFailed()
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		// Check account lock
		if u.LockedUntil != "" {
			if t, err := time.Parse(time.RFC3339, u.LockedUntil); err == nil && time.Now().Before(t) {
				verifyPassword(dummyHash(), pass)
				loginFailed()
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		// Only real password hashes are accepted (no "plain:"/"dev:" shortcuts).
		recordFailure := func() {
			loginFailed()
			// lock after 10 failed attempts (password or second factor)
			u.FailedAttempts++
			if u.FailedAttempts >= 10 {
				u.FailedAttempts = 0
				u.LockedUntil = time.Now().Add(15 * time.Minute).UTC().Format(time.RFC3339)
			}
			_ = users.UpsertUser(u)
		}
		if !verifyPassword(u.PasswordHash, pass) {
			recordFailure()
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		// Second factor: required whenever the user has enabled 2FA.
		if userHasTOTP(u) {
			if strings.TrimSpace(body.Code) == "" {
				httpx.WriteTypedError(w, http.StatusUnauthorized, "auth.totp.required", "Two-factor code required", 0)
				return
			}
			if !verifySecondFactor(cfg, &u, body.Code) {
				recordFailure()
				httpx.WriteTypedError(w, http.StatusUnauthorized, "auth.totp.invalid", "Invalid two-factor code", 0)
				return
			}
		}
		// success: reset counters
		rlStore.Clear(ipUserKey)
		u.FailedAttempts = 0
		u.LockedUntil = ""
		_ = users.UpsertUser(u)
		// Start the server-side session and set its cookies.
		rec, err := mgr.Create(u.ID, r.Header.Get("User-Agent"), ip, cfg.RefreshTTL(), body.RememberMe)
		if err == nil {
			err = issueAuthCookies(w, cfg, rec)
		}
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "session error")
			return
		}
		issueCSRFCookie(w, r, cfg.RefreshTTL(), false)
		writeJSON(w, okResponse{OK: true})
	})

	// Record refresh events in sessions store (best-effort)
	r.Post("/api/v1/auth/refresh", func(w http.ResponseWriter, r *http.Request) {
		// The refresh token names its session and that session's current
		// refresh id. A revoked or expired session can't be refreshed; an
		// old refresh id means the token was copied, and every session of
		// the user ends.
		uid, sid, rid, ok := decodeRefresh(r, cfg)
		if !ok {
			clearAuthCookies(w)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		rec, err := mgr.Refresh(sid, uid, rid, cfg.RefreshTTL())
		if err != nil {
			if errors.Is(err, session.ErrRefreshReuse) {
				Logger(cfg).Warn().Str("event", "auth.refresh.reuse").Str("uid", uid).Msg("refresh token reused; revoking all sessions")
			}
			clearAuthCookies(w)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if err := issueAuthCookies(w, cfg, rec); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "session error")
			return
		}
		issueCSRFCookie(w, r, cfg.RefreshTTL(), true)
		writeJSON(w, okResponse{OK: true})
	})

	// Logout ends this session only (it used to sign the user out on every
	// device). The session id comes from the access cookie or, once that has
	// expired, from the refresh cookie.
	r.Post("/api/v1/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if _, sid, ok := decodeSessionParts(r, cfg); ok {
			_ = mgr.RevokeSID(sid)
		} else if _, sid, _, ok := decodeRefresh(r, cfg); ok {
			_ = mgr.RevokeSID(sid)
		}
		clearAuthCookies(w)
		w.WriteHeader(http.StatusNoContent)
	})

	// Session info (single) for compatibility with nos-client
	r.Get("/api/v1/auth/session", func(w http.ResponseWriter, r *http.Request) {
		uid, ok := signedInUID(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if u, err := users.FindByID(uid); err == nil {
			// Minimal shape expected by FE
			writeJSON(w, sessionInfo{
				User: sessionUser{
					ID:       u.ID,
					Username: u.Username,
					Roles:    u.Roles,
					IsAdmin:  hasRole(u.Roles, "admin"),
				},
				ExpiresAt: time.Now().Add(cfg.AccessTTL()).UTC().Format(time.RFC3339),
			})
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	})

	// Protected API group (auth required)
	r.Group(func(pr chi.Router) {
		// Revoking is a signed-in POST like any other: CSRF-checked (pre-v1
		// #38: another site could make a browser sign out its sessions).
		pr.Use(requireAuth, requireCSRF)
		// Session endpoints (self scope)
		pr.Get("/api/v1/auth/sessions", func(w http.ResponseWriter, r *http.Request) {
			uid, ok := signedInUID(r)
			if !ok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			list := mgr.ListByUser(uid)
			// mark current
			curSID := r.Header.Get("X-SID")
			out := make([]sessionView, 0, len(list))
			for _, s := range list {
				out = append(out, sessionView{
					SID:        s.SID,
					CreatedAt:  s.CreatedAt,
					LastSeenAt: s.LastSeen,
					ExpiresAt:  s.ExpiresAt,
					IPPrefix:   s.IPPrefix,
					UserAgent:  s.UserAgent,
					Current:    s.SID == curSID,
				})
			}
			writeJSON(w, out)
		})
		pr.Post("/api/v1/auth/sessions/revoke", func(w http.ResponseWriter, r *http.Request) {
			uid, ok := signedInUID(r)
			if !ok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			var body sessionRevokeRequest
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Scope == "" {
				body.Scope = "current"
			}
			ip := clientIP(r, cfg) // for the log; not the client's own claim
			switch body.Scope {
			case "current":
				cur := r.Header.Get("X-SID")
				if cur != "" {
					_ = mgr.RevokeSID(cur)
				}
				clearAuthCookies(w)
				Logger(cfg).Info().Str("event", "auth.session.revoke").Str("userId", uid).Str("scope", "current").Str("sid", cur).Str("ip", ip).Msg("")
			case "all":
				_ = mgr.RevokeAll(uid)
				clearAuthCookies(w)
				Logger(cfg).Info().Str("event", "auth.session.revoke").Str("userId", uid).Str("scope", "all").Str("ip", ip).Msg("")
			case "sid":
				if body.SID == "" {
					httpx.WriteError(w, http.StatusBadRequest, "sid required")
					return
				}
				// validate ownership
				owned := false
				for _, s := range mgr.ListByUser(uid) {
					if s.SID == body.SID {
						owned = true
						break
					}
				}
				if !owned {
					httpx.WriteError(w, http.StatusForbidden, "not your session")
					return
				}
				_ = mgr.RevokeSID(body.SID)
				Logger(cfg).Info().Str("event", "auth.session.revoke").Str("userId", uid).Str("scope", "sid").Str("sid", body.SID).Str("ip", ip).Msg("")
			default:
				httpx.WriteError(w, http.StatusBadRequest, "invalid scope")
				return
			}
			writeJSON(w, okResponse{OK: true})
		})
	})

	r.Get("/api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
		if uid, ok := signedInUID(r); ok {
			if u, err := users.FindByID(uid); err == nil {
				writeJSON(w, meResponse{User: meUser{ID: u.ID, Username: u.Username, Roles: u.Roles}})
				return
			}
		}
		w.WriteHeader(http.StatusUnauthorized)
	})

	// (POST /api/v1/auth/totp/setup and /totp/confirm were removed: they were
	// reachable without signing in and never checked the password. TOTP is
	// enrolled through the authenticated /api/v1/auth/totp/enroll and /verify.)

}

// verifyPassword checks a password against a hash (tests count its calls).
var verifyPassword = pwhash.VerifyPassword

// dummyHash is a hash no password matches in practice, made like real ones.
// Sign-in checks the password against it when the user is unknown or the
// account locked, so those answers take as long as a wrong password (pre-v1
// #40: they came back without hashing, which told which names exist).
var dummyHash = sync.OnceValue(func() string {
	h, err := pwhash.HashPassword("nOS: no such user, or locked")
	if err != nil {
		return ""
	}
	return h
})
