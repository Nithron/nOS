package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// memSecrets is a keychain in memory.
type memSecrets struct {
	m    map[string]string
	fail bool
}

func (s *memSecrets) Get(k string) (string, error) {
	if s.fail {
		return "", errors.New("no keychain")
	}
	return s.m[k], nil
}
func (s *memSecrets) Set(k, v string) error {
	if s.fail {
		return errors.New("no keychain")
	}
	s.m[k] = v
	return nil
}
func (s *memSecrets) Delete(k string) error { delete(s.m, k); return nil }

// With a keychain, the device's tokens live there, not in the
// configuration file (pre-v1 #78): tokens already in the file move in, the
// file keeps none, later loads read them back, and a refresh updates them.
func TestTokensMoveToTheKeychain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg, _ := LoadFrom(path)
	_ = cfg.Update(func(c *Config) {
		c.ServerURL, c.DeviceToken, c.RefreshToken = "https://nas.local", "nos_dt_a", "nos_rt_a"
	})

	keys := &memSecrets{m: map[string]string{}}
	cfg, _ = LoadFrom(path)
	if err := cfg.UseSecretStore(keys); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "nos_dt_") || strings.Contains(string(raw), "nos_rt_") {
		t.Fatalf("the file still has tokens: %s", raw)
	}
	if keys.m["device_token"] != "nos_dt_a" || keys.m["refresh_token"] != "nos_rt_a" {
		t.Fatalf("keychain %v", keys.m)
	}

	again, _ := LoadFrom(path)
	if again.DeviceToken != "" {
		t.Fatalf("a load without the keychain got %q", again.DeviceToken)
	}
	if err := again.UseSecretStore(keys); err != nil || again.GetDeviceToken() != "nos_dt_a" {
		t.Fatalf("from the keychain: %q %v", again.GetDeviceToken(), err)
	}
	_ = again.Update(func(c *Config) { c.DeviceToken, c.RefreshToken = "nos_dt_b", "nos_rt_b" }) // a refresh
	if keys.m["device_token"] != "nos_dt_b" {
		t.Fatalf("keychain after a refresh: %v", keys.m)
	}
	if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "nos_dt_") {
		t.Fatalf("a refresh wrote tokens to the file: %s", raw)
	}
}

// Without a usable keychain (Linux with no Secret Service) the tokens stay
// in the file, 0600, and the error says so.
func TestNoKeychainKeepsTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg, _ := LoadFrom(path)
	_ = cfg.Update(func(c *Config) { c.ServerURL, c.DeviceToken = "https://nas.local", "nos_dt_a" })
	cfg, _ = LoadFrom(path)
	if err := cfg.UseSecretStore(&memSecrets{m: map[string]string{}, fail: true}); err == nil {
		t.Fatal("no error without a keychain")
	}
	if cfg.GetDeviceToken() != "nos_dt_a" {
		t.Fatalf("token %q", cfg.GetDeviceToken())
	}
	if raw, _ := os.ReadFile(path); !strings.Contains(string(raw), "nos_dt_a") {
		t.Fatalf("the file lost the token: %s", raw)
	}
}

// The keychain couldn't be read at start and the device was paired again:
// the file holds the new tokens and no longer points at the keychain, so
// the keychain's old tokens don't come back once it works again.
func TestPairingWithoutKeychainWins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	keys := &memSecrets{m: map[string]string{}}
	cfg, _ := LoadFrom(path)
	_ = cfg.Update(func(c *Config) {
		c.ServerURL, c.DeviceToken, c.RefreshToken = "https://nas.local", "nos_dt_a", "nos_rt_a"
	})
	_ = cfg.UseSecretStore(keys)

	cfg, _ = LoadFrom(path)
	if err := cfg.UseSecretStore(&memSecrets{fail: true}); err == nil {
		t.Fatal("no error from a failing keychain")
	}
	_ = cfg.SetTokens("nos_dt_b", "nos_rt_b") // paired again
	if raw, _ := os.ReadFile(path); !strings.Contains(string(raw), "nos_dt_b") || strings.Contains(string(raw), `"tokens_in_keychain": true`) {
		t.Fatalf("file after pairing again: %s", raw)
	}

	cfg, _ = LoadFrom(path)
	if err := cfg.UseSecretStore(keys); err != nil || cfg.GetDeviceToken() != "nos_dt_b" || keys.m["device_token"] != "nos_dt_b" {
		t.Fatalf("token %q, keychain %v, %v", cfg.GetDeviceToken(), keys.m, err)
	}
}

// While the keychain can't be read, a save of other settings keeps the
// file pointing at it: the tokens come back once it works again.
func TestKeychainPointerKeptWhileUnavailable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	keys := &memSecrets{m: map[string]string{}}
	cfg, _ := LoadFrom(path)
	_ = cfg.Update(func(c *Config) {
		c.ServerURL, c.DeviceToken, c.RefreshToken = "https://nas.local", "nos_dt_a", "nos_rt_a"
	})
	_ = cfg.UseSecretStore(keys)

	cfg, _ = LoadFrom(path)
	_ = cfg.UseSecretStore(&memSecrets{fail: true})
	_ = cfg.Update(func(c *Config) { c.PollIntervalSecs = 60 })

	cfg, _ = LoadFrom(path)
	if err := cfg.UseSecretStore(keys); err != nil || cfg.GetDeviceToken() != "nos_dt_a" {
		t.Fatalf("token %q %v", cfg.GetDeviceToken(), err)
	}
}
