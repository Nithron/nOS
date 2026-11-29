package server

import (
	"net/http"
	"testing"

	"nos/backend/nosd/internal/config"
)

// Pool import goes through nos-agent's one operation, reports its errors and
// records the pool only once it is mounted.
func TestPoolImportThroughTheAgent(t *testing.T) {
	e := newLoginEnv(t, false)
	t.Setenv("NOS_ETC_DIR", t.TempDir())
	e.r = NewRouter(config.FromEnv())
	admin, csrf := e.signIn(t)

	if res := e.call(http.MethodPost, "/api/v1/pools/import", `{"label":"x"}`, admin, csrf); res.Code != http.StatusBadRequest {
		t.Fatalf("no uuid: %d", res.Code)
	}

	e.agent.fail["/v1/pools/import"] = "no filesystem with UUID 0f6c3a52-8b1e-4f0e-9c1a-2b3c4d5e6f70"
	res := e.call(http.MethodPost, "/api/v1/pools/import", `{"uuid":"0F6C3A52-8B1E-4F0E-9C1A-2B3C4D5E6F70","label":"My Pool!","mountOptions":"noatime"}`, admin, csrf)
	if res.Code != http.StatusBadGateway {
		t.Fatalf("agent failure answered %d %s", res.Code, res.Body)
	}
	if st, _ := loadPoolOptions(config.FromEnv()); len(st.Records) != 0 {
		t.Fatalf("recorded a pool that wasn't imported: %+v", st.Records)
	}

	delete(e.agent.fail, "/v1/pools/import")
	res = e.call(http.MethodPost, "/api/v1/pools/import", `{"uuid":"0F6C3A52-8B1E-4F0E-9C1A-2B3C4D5E6F70","label":"My Pool!","mountOptions":"noatime"}`, admin, csrf)
	if res.Code != http.StatusOK {
		t.Fatalf("import: %d %s", res.Code, res.Body)
	}
	var sent map[string]any
	for _, c := range e.agent.calls {
		if c.Path == "/v1/pools/import" {
			sent = c.Body
		}
		if c.Path == "/v1/fstab/ensure" || c.Path == "/v1/run" || c.Path == "/v1/fs/mkdir" {
			t.Fatalf("import still calls %s", c.Path)
		}
	}
	if sent["uuid"] != "0f6c3a52-8b1e-4f0e-9c1a-2b3c4d5e6f70" || sent["mountpoint"] != "/mnt/my_pool" || sent["mount_options"] != "noatime" {
		t.Fatalf("agent got %v", sent)
	}
	if st, _ := loadPoolOptions(config.FromEnv()); len(st.Records) != 1 || st.Records[0].Mount != "/mnt/my_pool" {
		t.Fatalf("recorded %+v", st.Records)
	}
}
