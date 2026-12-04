package server

import "net/http"

// The users, for administrators (F-15).
func init() {
	describe("GET", "/api/v1/users", opTypes{Out: []UserAccount{}})
	describe("POST", "/api/v1/users", opTypes{In: CreateUserRequest{}, Out: UserAccount{}, Status: http.StatusCreated})
	describe("GET", "/api/v1/users/{id}", opTypes{Out: UserAccount{}})
	describe("PUT", "/api/v1/users/{id}", opTypes{In: UpdateUserRequest{}, Out: UserAccount{}})
	describe("DELETE", "/api/v1/users/{id}", opTypes{})
	describe("POST", "/api/v1/users/{id}/roles", opTypes{In: UpdateUserRequest{}, Out: UserAccount{}})
	describe("POST", "/api/v1/users/{id}/reset-password", opTypes{In: resetPasswordRequest{}})
	describe("POST", "/api/v1/users/{id}/2fa/disable", opTypes{Out: UserAccount{}})
}
