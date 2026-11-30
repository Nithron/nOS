package server

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	userstore "nos/backend/nosd/internal/auth/store"
)

// Two administrators demoted at the same moment leave one (pre-v1 #42: the
// handler counted admins, then saved, so both could pass the count).
func TestConcurrentDemotionsLeaveAnAdmin(t *testing.T) {
	e := newLoginEnv(t, false) // alice, an admin
	admin, csrf := e.signIn(t)
	res := e.call(http.MethodPost, "/api/v1/users", `{"username":"carol","password":"Carol-Secret-1","roles":["admin"]}`, admin, csrf)
	var carol UserAccount
	_ = json.Unmarshal(res.Body.Bytes(), &carol)
	if res.Code != http.StatusCreated && res.Code != http.StatusOK {
		t.Fatalf("create carol: %d %s", res.Code, res.Body.String())
	}
	alice, _ := mustStore(t, e).FindByUsername("alice")
	for round := 0; round < 20; round++ {
		// Both admins again (through the store: a demoted alice can't).
		st := mustStore(t, e)
		for _, name := range []string{"alice", "carol"} {
			u, _ := st.FindByUsername(name)
			u.Roles = []string{"admin"}
			if err := st.UpsertUser(u); err != nil {
				t.Fatal(err)
			}
		}
		var wg sync.WaitGroup
		for _, id := range []string{alice.ID, carol.ID} {
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				e.call(http.MethodPost, "/api/v1/users/"+id+"/roles", `{"roles":["user"]}`, admin, csrf)
			}(id)
		}
		wg.Wait()
		if !mustStore(t, e).HasAdmin() {
			t.Fatalf("round %d: no administrator left", round)
		}
	}
}

func mustStore(t *testing.T, e loginEnv) *userstore.Store {
	t.Helper()
	s, err := userstore.New(e.users)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
