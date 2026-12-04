package server

// Sign-in, sessions, two-factor sign-in and the user's own password (F-15).
func init() {
	describe("POST", "/api/v1/auth/login", opTypes{In: loginRequest{}, Out: okResponse{}})
	describe("POST", "/api/v1/auth/refresh", opTypes{Out: okResponse{}})
	describe("POST", "/api/v1/auth/logout", opTypes{})
	describe("GET", "/api/v1/auth/session", opTypes{Out: sessionInfo{}})
	describe("GET", "/api/v1/auth/sessions", opTypes{Out: []sessionView{}})
	describe("POST", "/api/v1/auth/sessions/revoke", opTypes{In: sessionRevokeRequest{}, Out: okResponse{}})
	describe("GET", "/api/v1/auth/me", opTypes{Out: meResponse{}})
	describe("POST", "/api/v1/auth/password", opTypes{In: ChangePasswordRequest{}, Out: passwordChanged{}})

	// The setup wizard's enrollment.
	describe("GET", "/api/v1/auth/totp/enroll", opTypes{Out: totpEnrollment{}})
	describe("POST", "/api/v1/auth/totp/enroll", opTypes{Out: totpEnrollment{}})
	describe("POST", "/api/v1/auth/totp/verify", opTypes{In: totpCodeRequest{}, Out: totpVerified{}})

	// The settings page's.
	describe("GET", "/api/v1/auth/2fa/status", opTypes{Out: twoFactorStatus{}})
	describe("POST", "/api/v1/auth/2fa/enroll", opTypes{In: passwordRequest{}, Out: twoFactorEnrollment{}})
	describe("POST", "/api/v1/auth/2fa/verify", opTypes{In: totpCodeRequest{}, Out: twoFactorChange{}})
	describe("POST", "/api/v1/auth/2fa/disable", opTypes{Out: twoFactorChange{}})
	describe("POST", "/api/v1/auth/2fa/backup-codes", opTypes{Out: backupCodes{}})
}
