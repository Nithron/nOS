package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Every failed sign-in checks one password, so an unknown or locked account
// answers as slowly as a wrong password (pre-v1 #40: an unknown name came
// back without hashing, which told which names exist).
func TestLoginChecksAPasswordForEveryAnswer(t *testing.T) {
	e := newLoginEnv(t, false)
	old := verifyPassword
	t.Cleanup(func() { verifyPassword = old })
	calls := 0
	verifyPassword = func(hash, pass string) bool {
		calls++
		return old(hash, pass)
	}
	attempt := func(user, pass string) (int, int) {
		calls = 0
		code, _ := e.loginAs(user, pass)
		return code, calls
	}
	if code, n := attempt("mallory", "Correct-Horse-9"); code != http.StatusUnauthorized || n != 1 {
		t.Errorf("unknown user: %d after %d password checks, want 401 after 1", code, n)
	}
	if code, n := attempt("alice", "wrong"); code != http.StatusUnauthorized || n != 1 {
		t.Errorf("wrong password: %d after %d checks, want 401 after 1", code, n)
	}
	for i := 0; i < 10; i++ { // the tenth failure locks the account
		attempt("alice", "wrong")
	}
	if code, n := attempt("alice", "Correct-Horse-9"); code != http.StatusUnauthorized || n != 1 {
		t.Errorf("locked account: %d after %d checks, want 401 after 1", code, n)
	}
}

// loginAs signs in as user without a second factor.
func (e loginEnv) loginAs(user, password string) (int, string) {
	b, _ := json.Marshal(map[string]string{"username": user, "password": password})
	res := httptest.NewRecorder()
	e.r.ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(b)))
	return res.Code, res.Body.String()
}
