package apps

import (
	"encoding/json"
	"strings"
	"testing"

	"nos/backend/nosd/pkg/apps"
)

func TestWithoutSecrets(t *testing.T) {
	schema := []byte(`{"properties":{
		"NEXTCLOUD_ADMIN_USER":{"type":"string"},
		"NEXTCLOUD_ADMIN_PASSWORD":{"type":"string","format":"password"},
		"DB_PASS":{"type":"string","writeOnly":true},
		"REDIS_PASSWORD":{"type":"string","format":"password"}}}`)
	app := apps.InstalledApp{ID: "nextcloud", Params: map[string]interface{}{
		"NEXTCLOUD_ADMIN_USER": "admin", "NEXTCLOUD_ADMIN_PASSWORD": "s3cret!", "DB_PASS": "db-pw",
		"REDIS_PASSWORD": "", "SMTP_TOKEN": "tok", "HTTP_PORT": "8080",
	}}
	shown, set := withoutSecrets(app, schema)
	out, _ := json.Marshal(shown)
	for _, secret := range []string{"s3cret!", "db-pw", "tok"} {
		if strings.Contains(string(out), secret) {
			t.Errorf("%q in the API answer: %s", secret, out)
		}
	}
	if shown.Params["NEXTCLOUD_ADMIN_USER"] != "admin" || shown.Params["HTTP_PORT"] != "8080" {
		t.Errorf("ordinary params dropped: %v", shown.Params)
	}
	// Set secrets are named, empty ones aren't; the stored app is unchanged.
	if strings.Join(set, ",") != "DB_PASS,NEXTCLOUD_ADMIN_PASSWORD,SMTP_TOKEN" {
		t.Errorf("secrets set: %v", set)
	}
	if app.Params["NEXTCLOUD_ADMIN_PASSWORD"] != "s3cret!" {
		t.Error("the stored params were changed")
	}
	// An app without secrets is unchanged.
	plain := apps.InstalledApp{ID: "whoami", Params: map[string]interface{}{"WHOAMI_PORT": "8080"}}
	if got, set := withoutSecrets(plain, nil); len(set) != 0 || got.Params["WHOAMI_PORT"] != "8080" {
		t.Errorf("plain app: %v %v", got.Params, set)
	}
}
