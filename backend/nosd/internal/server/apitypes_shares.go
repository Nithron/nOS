package server

import "net/http"

// The shares and SMB accounts' bodies (F-15; the pattern for every area:
// one describe per operation, the types the handlers decode and write).
func init() {
	describe("GET", "/api/v1/shares", opTypes{Out: []shareView{}})
	describe("POST", "/api/v1/shares", opTypes{In: shareInput{}, Out: shareView{}, Status: http.StatusCreated})
	describe("GET", "/api/v1/shares/{name}", opTypes{Out: shareView{}})
	describe("PUT", "/api/v1/shares/{name}", opTypes{In: shareInput{}, Out: shareView{}})
	describe("PATCH", "/api/v1/shares/{name}", opTypes{In: shareInput{}, Out: shareView{}})
	describe("DELETE", "/api/v1/shares/{name}", opTypes{})
	describe("GET", "/api/v1/shares/{name}/usage", opTypes{Out: shareUsage{}})
	describe("POST", "/api/v1/shares/{name}/test", opTypes{In: shareTestRequest{}, Out: shareTestResult{}})
	describe("GET", "/api/v1/shares/apply-status", opTypes{Out: applyStatus{}})
	describe("POST", "/api/v1/shares/apply", opTypes{Out: applyStatus{}})
	describe("GET", "/api/v1/smb/users", opTypes{Out: []string{}})
	describe("POST", "/api/v1/smb/users", opTypes{In: smbUserRequest{}, Out: okResponse{}})
}
