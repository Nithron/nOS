package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"nos/backend/nosd/internal/config"
)

// recoverAs calls POST /api/v1/setup/recover from this machine (no proxy
// headers), as any local process can.
func recoverAs(r http.Handler) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup/recover", bytes.NewBufferString(`{"confirm":"yes","delete_users":true}`))
	req.RemoteAddr = "127.0.0.1:50000"
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	return res
}

// Outside recovery mode nobody can reset setup or delete the users: any local
// process could, and then read the new setup code and become admin.
func TestSetupRecoverOnlyInRecoveryMode(t *testing.T) {
	e := newLoginEnv(t, false)
	t.Setenv("NOS_RECOVERY", "0")
	e.r = NewRouter(config.FromEnv())
	if res := recoverAs(e.r); res.Code == http.StatusOK {
		t.Fatalf("outside recovery mode: %d %s", res.Code, res.Body)
	}
	if _, err := os.Stat(e.users); err != nil {
		t.Fatalf("the users are gone: %v", err)
	}

	t.Setenv("NOS_RECOVERY", "1")
	e.r = NewRouter(config.FromEnv())
	if res := recoverAs(e.r); res.Code != http.StatusOK {
		t.Fatalf("in recovery mode: %d %s", res.Code, res.Body)
	}
	if _, err := os.Stat(e.users); !os.IsNotExist(err) {
		t.Fatal("recovery didn't delete the users")
	}
}
