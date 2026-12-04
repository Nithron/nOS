package server

// The recovery API: recovery mode only, from this machine (F-15).
func init() {
	describe("POST", "/api/v1/recovery/reset-password", opTypes{In: recoveryPasswordRequest{}, Out: okResponse{}})
	describe("POST", "/api/v1/recovery/disable-2fa", opTypes{In: recoveryUserRequest{}, Out: okResponse{}})
	describe("POST", "/api/v1/recovery/generate-otp", opTypes{Out: setupCode{}})
}
