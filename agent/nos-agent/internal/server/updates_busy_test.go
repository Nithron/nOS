package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// An update isn't started while a rollback runs, nor a rollback while an
// update runs (pre-v1 #57: apply checked only for a running update).
func TestApplyRefusesWhileARollbackRuns(t *testing.T) {
	old := readUnit
	t.Cleanup(func() { readUnit = old })
	running := map[string]bool{revertUnit: true}
	readUnit = func(unit string) UpdateUnitStatus {
		if running[unit] {
			return UpdateUnitStatus{State: "running"}
		}
		return UpdateUnitStatus{State: "none"}
	}
	res := httptest.NewRecorder()
	handleUpdatesApply(res, httptest.NewRequest(http.MethodPost, "/v1/updates/apply", strings.NewReader(`{"packages":["nosd"]}`)))
	if res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), "rollback") {
		t.Fatalf("apply during a rollback: %d %s", res.Code, res.Body.String())
	}
	running = map[string]bool{updateUnit: true}
	if msg := updatesBusy(); !strings.Contains(msg, "update") {
		t.Fatalf("an update running: %q", msg)
	}
	running = map[string]bool{}
	if msg := updatesBusy(); msg != "" {
		t.Fatalf("nothing running: %q", msg)
	}
}
