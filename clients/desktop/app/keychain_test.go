package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"nos/clients/sync-core/config"
)

// The desktop app's tokens go to the OS keychain (here go-keyring's mock)
// and out of the configuration file (pre-v1 #78).
func TestKeychainHoldsTheTokens(t *testing.T) {
	keyring.MockInit()
	path := filepath.Join(t.TempDir(), "config.json")
	cfg, _ := config.LoadFrom(path)
	_ = cfg.Update(func(c *config.Config) {
		c.ServerURL, c.DeviceToken, c.RefreshToken = "https://nas.local", "nos_dt_a", "nos_rt_a"
	})
	if err := cfg.UseSecretStore(keychain{service: keychainService}); err != nil {
		t.Fatal(err)
	}
	if v, err := keyring.Get(keychainService, "device_token"); err != nil || v != "nos_dt_a" {
		t.Fatalf("keychain: %q %v", v, err)
	}
	if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "nos_dt_a") {
		t.Fatalf("the file has the token: %s", raw)
	}
	again, _ := config.LoadFrom(path)
	if err := again.UseSecretStore(keychain{service: keychainService}); err != nil || again.GetDeviceToken() != "nos_dt_a" {
		t.Fatalf("reloaded: %q %v", again.GetDeviceToken(), err)
	}
}
