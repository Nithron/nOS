package server

import (
	"net/http"

	"nos/backend/nosd/internal/groups"
)

// The groups (F-15). A change takes the whole group; its name in the body
// counts only when creating one.
func init() {
	describe("GET", "/api/v1/groups", opTypes{Out: []groups.Group{}})
	describe("POST", "/api/v1/groups", opTypes{In: groupInput{}, Out: groups.Group{}, Status: http.StatusCreated})
	describe("GET", "/api/v1/groups/{name}", opTypes{Out: groups.Group{}})
	describe("PUT", "/api/v1/groups/{name}", opTypes{In: groupInput{}, Out: groups.Group{}})
	describe("PATCH", "/api/v1/groups/{name}", opTypes{In: groupInput{}, Out: groups.Group{}})
	describe("DELETE", "/api/v1/groups/{name}", opTypes{})
}
