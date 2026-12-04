package server

import "net/http"

// The API tokens (F-15).
func init() {
	describe("GET", "/api/v1/tokens", opTypes{Out: tokenList{}})
	describe("POST", "/api/v1/tokens", opTypes{In: tokenCreateRequest{}, Out: tokenCreated{}, Status: http.StatusCreated})
	describe("DELETE", "/api/v1/tokens/{id}", opTypes{})
}
