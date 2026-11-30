package server

import (
	"net/http"
	"testing"
)

// A service's log and its restart go through the agent (nosd, as nos, can
// do neither), for administrators; an agent refusal is a 403
// (pre-v1 #27, #28).
func TestServiceLogsAndRestartThroughTheAgent(t *testing.T) {
	e := newLoginEnv(t, false)
	admin, csrf := e.signIn(t)
	if res := e.call(http.MethodGet, "/api/v1/health/services/smbd/logs?lines=50", "", admin, csrf); res.Code != http.StatusOK {
		t.Fatalf("logs: %d %s", res.Code, res.Body.String())
	}
	calls := e.agent.called("/v1/journal")
	if len(calls) != 1 || calls[0].Body["unit"] != "smbd" || calls[0].Body["lines"] != float64(50) {
		t.Fatalf("journal calls: %+v", calls)
	}
	if res := e.call(http.MethodPost, "/api/v1/health/services/caddy/restart", "", admin, csrf); res.Code != http.StatusOK {
		t.Fatalf("restart: %d %s", res.Code, res.Body.String())
	}
	if calls := e.agent.called("/v1/service/restart"); len(calls) != 1 || calls[0].Body["unit"] != "caddy" {
		t.Fatalf("restart calls: %+v", calls)
	}

	e.agent.mu.Lock()
	e.agent.fail["/v1/service/restart"] = `unit "nosd" can't be restarted from nOS`
	e.agent.mu.Unlock()
	if res := e.call(http.MethodPost, "/api/v1/health/services/nosd/restart", "", admin, csrf); res.Code != http.StatusForbidden {
		t.Fatalf("an agent refusal: %d %s", res.Code, res.Body.String())
	}

	if res := e.call(http.MethodPost, "/api/v1/users", `{"username":"bob","password":"Bob-Secret-1","roles":["user"]}`, admin, csrf); res.Code != http.StatusCreated {
		t.Fatalf("create bob: %d", res.Code)
	}
	bob, bobCSRF := e.signInAs(t, "bob", "Bob-Secret-1")
	if res := e.call(http.MethodGet, "/api/v1/health/services/smbd/logs", "", bob, bobCSRF); res.Code != http.StatusForbidden {
		t.Fatalf("a user read a service's log: %d", res.Code)
	}
}
