package server

import (
	"net/http"
	"strings"
	"testing"
)

// nosd reads app status and logs through the agent: it has no Docker access.
func TestAppReadOps(t *testing.T) {
	h := newFakeAppHost()
	for _, c := range []struct {
		req  AppOpRequest
		want string
	}{
		{AppOpRequest{Op: "status", AppID: "whoami"}, "/usr/lib/nos/apps/nos-app-helper.sh app-status whoami"},
		{AppOpRequest{Op: "ps", AppID: "whoami"}, "/usr/lib/nos/apps/nos-app-helper.sh compose-ps /srv/apps/whoami/config"},
		{AppOpRequest{Op: "logs", AppID: "whoami", Tail: 50, Timestamps: true, Container: "web"},
			"docker compose --project-directory /srv/apps/whoami -f /srv/apps/whoami/config/docker-compose.yml --env-file /srv/apps/whoami/config/.env --project-name nos-app-whoami logs --no-color --tail 50 --timestamps web"},
		{AppOpRequest{Op: "logs", AppID: "whoami", Tail: 999999},
			"docker compose --project-directory /srv/apps/whoami -f /srv/apps/whoami/config/docker-compose.yml --env-file /srv/apps/whoami/config/.env --project-name nos-app-whoami logs --no-color --tail 100"},
	} {
		h.ran = nil
		if _, code, err := runAppOp(h, c.req); err != nil {
			t.Fatalf("%+v: %d %v", c.req, code, err)
		}
		if len(h.ran) != 1 || h.ran[0] != c.want {
			t.Errorf("%s ran %v\nwant %s", c.req.Op, h.ran, c.want)
		}
	}
	h.ran = nil
	for _, bad := range []string{"web;reboot", "../x", "-f"} {
		if _, code, err := runAppOp(h, AppOpRequest{Op: "logs", AppID: "whoami", Container: bad}); err == nil || code != http.StatusBadRequest {
			t.Errorf("container %q: %d %v", bad, code, err)
		}
	}
	if len(h.ran) != 0 {
		t.Fatalf("a refused request ran %v", h.ran)
	}
	if args, _ := logsArgs(AppOpRequest{AppID: "whoami"}, true); !strings.Contains(strings.Join(args, " "), "--follow") {
		t.Fatal("follow missing")
	}
}
