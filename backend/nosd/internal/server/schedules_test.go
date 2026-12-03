package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"nos/backend/nosd/internal/config"
)

// The real schedules API answers /api/v1/schedules (an in-memory stand-in
// with made-up entries used to answer it, and the Schedules page's save
// failed), and saving applies the timers through one nos-agent operation.
func TestSchedulesAreServedAndApplied(t *testing.T) {
	e := newLoginEnv(t, false)
	t.Setenv("NOS_ETC_DIR", t.TempDir())
	e.r = NewRouter(config.FromEnv())
	admin, csrf := e.signIn(t)

	res := e.call(http.MethodGet, "/api/v1/schedules", "", admin, "")
	var got map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got["smartScan"] == nil || got["btrfsScrub"] == nil {
		t.Fatalf("GET: %d %s", res.Code, res.Body)
	}

	body := `{"smartScan":"Mon 04:00","btrfsScrub":"*-*-01 05:00"}`
	if res := e.call(http.MethodPost, "/api/v1/schedules", body, admin, csrf); res.Code != http.StatusOK {
		t.Fatalf("POST: %d %s", res.Code, res.Body)
	}
	var applied map[string]any
	for _, c := range e.agent.calls {
		if c.Path == "/v1/schedules/apply" {
			applied = c.Body
		}
		if c.Path == "/v1/fs/write" {
			t.Fatal("schedules written through /v1/fs/write")
		}
	}
	// A body without the self-test keeps the one in force (F-2).
	if applied["smart_scan"] != "Mon 04:00" || applied["btrfs_scrub"] != "*-*-01 05:00" || applied["smart_test"] != "Sat 02:00" {
		t.Fatalf("agent got %v", applied)
	}
	res = e.call(http.MethodGet, "/api/v1/schedules", "", admin, "")
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got["smartScan"] != "Mon 04:00" || got["smartTest"] != "Sat 02:00" {
		t.Fatalf("not saved: %s", res.Body)
	}

	// The SMART self-test's schedule is set like the others, and checked.
	body3 := `{"smartScan":"Mon 04:00","btrfsScrub":"*-*-01 05:00","smartTest":"Wed 01:30"}`
	if res := e.call(http.MethodPost, "/api/v1/schedules", body3, admin, csrf); res.Code != http.StatusOK {
		t.Fatalf("POST with the self-test: %d %s", res.Code, res.Body)
	}
	res = e.call(http.MethodGet, "/api/v1/schedules", "", admin, "")
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got["smartTest"] != "Wed 01:30" {
		t.Fatalf("self-test not saved: %s", res.Body)
	}
	bad := `{"smartScan":"Mon 04:00","btrfsScrub":"*-*-01 05:00","smartTest":"Wed;reboot"}`
	if res := e.call(http.MethodPost, "/api/v1/schedules", bad, admin, csrf); res.Code != http.StatusBadRequest {
		t.Fatalf("a bad self-test schedule: %d", res.Code)
	}

	// A user may read them, not change them.
	if res := e.call(http.MethodPost, "/api/v1/users", `{"username":"bob","password":"Bob-Secret-1"}`, admin, csrf); res.Code != http.StatusCreated {
		t.Fatalf("create bob: %d", res.Code)
	}
	bob, bobCSRF := e.signInAs(t, "bob", "Bob-Secret-1")
	if res := e.call(http.MethodPost, "/api/v1/schedules", body, bob, bobCSRF); res.Code != http.StatusForbidden {
		t.Fatalf("a user changed the schedules: %d", res.Code)
	}
}
