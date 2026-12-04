package server

import "net/http"

// The first-boot setup wizard (F-15).
func init() {
	// Once an administrator exists it answers {firstBoot: false,
	// otpRequired: false, complete: true}, the same type.
	describe("GET", "/api/v1/setup/state", opTypes{Out: setupState{}})
	describe("POST", "/api/v1/setup/otp/verify", opTypes{In: setupOTPRequest{}, Out: setupOTPVerified{}})
	// 200 with no body.
	describe("POST", "/api/v1/setup/first-admin", opTypes{In: firstAdminRequest{}, Status: http.StatusOK})
	describe("POST", "/api/v1/setup/complete", opTypes{})
	// Recovery mode only, from this machine.
	describe("POST", "/api/v1/setup/recover", opTypes{In: setupRecoverRequest{}, Out: okResponse{}})
}
