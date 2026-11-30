package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

// An NFS client acts by user id, so the API shows each user's Unix uid, the
// one their NFS client's user needs (pre-v1 #127).
func TestUsersShowTheirUnixUID(t *testing.T) {
	old := lookupUnixUID
	lookupUnixUID = func(name string) (int, bool) {
		if name == "bob" {
			return 1001, true
		}
		return 0, false
	}
	t.Cleanup(func() { lookupUnixUID = old })

	e := newLoginEnv(t, false)
	admin, csrf := e.signIn(t)
	if res := e.call(http.MethodPost, "/api/v1/users", `{"username":"bob","password":"Bob-Secret-1"}`, admin, csrf); res.Code != http.StatusCreated {
		t.Fatalf("create bob: %d %s", res.Code, res.Body.String())
	}
	res := e.call(http.MethodGet, "/api/v1/users", "", admin, csrf)
	var users []struct {
		Username string `json:"username"`
		UnixUID  *int   `json:"unix_uid"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &users); err != nil {
		t.Fatal(err)
	}
	got := map[string]*int{}
	for _, u := range users {
		got[u.Username] = u.UnixUID
	}
	if got["bob"] == nil || *got["bob"] != 1001 {
		t.Errorf("bob's unix_uid: %v", got["bob"])
	}
	if uid, ok := got["alice"]; !ok || uid != nil {
		t.Errorf("a user without a Unix account shows no uid: %v (listed: %v)", uid, ok)
	}
}
