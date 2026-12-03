package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"nos/clients/sync-core/config"
)

// A server that keeps refusing the token gets one refresh, then an error
// (the client used to refresh and retry for as long as it got 401).
func TestRefreshesOnceOn401(t *testing.T) {
	var refreshes, calls atomic.Int32
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/sync/devices/refresh" {
			refreshes.Add(1)
			_, _ = w.Write([]byte(`{"device_token":"nos_dt_new","refresh_token":"nos_rt_new"}`))
			return
		}
		calls.Add(1)
		sent = append(sent, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Update(func(c *config.Config) {
		c.ServerURL, c.DeviceID, c.DeviceToken, c.RefreshToken = srv.URL, "dev1", "nos_dt_paired", "nos_rt_old"
	}); err != nil {
		t.Fatal(err)
	}
	if err := NewClient(cfg).HealthCheck(context.Background()); err == nil {
		t.Fatal("a 401 after the refresh wasn't an error")
	}
	if refreshes.Load() != 1 || calls.Load() != 2 {
		t.Fatalf("refreshes %d, calls %d; want 1 and 2", refreshes.Load(), calls.Load())
	}
	// The paired token first, then the refreshed one, which is kept.
	if sent[0] != "Bearer nos_dt_paired" || sent[1] != "Bearer nos_dt_new" || cfg.GetDeviceToken() != "nos_dt_new" {
		t.Fatalf("sent %q, kept %q", sent, cfg.GetDeviceToken())
	}
}

// Requests refused together refresh once, with the refresh token they had;
// the rest use the new device token (pre-v1 #89: each refreshed, the later
// ones with a refresh token already spent).
func TestParallelRefusalsRefreshOnce(t *testing.T) {
	var mu sync.Mutex
	device, refresh := "nos_dt_1", "nos_rt_1"
	var refreshes, spent atomic.Int32
	release := make(chan struct{})
	var waiting atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/api/v1/sync/devices/refresh" {
			var body struct {
				RefreshToken string `json:"refresh_token"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.RefreshToken != refresh {
				spent.Add(1)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			n := refreshes.Add(1)
			device, refresh = fmt.Sprintf("nos_dt_%d", n+1), fmt.Sprintf("nos_rt_%d", n+1)
			_ = json.NewEncoder(w).Encode(map[string]string{"device_token": device, "refresh_token": refresh})
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+device {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Update(func(c *config.Config) {
		c.ServerURL, c.DeviceID, c.DeviceToken, c.RefreshToken = srv.URL, "dev1", "nos_dt_0", "nos_rt_1"
	}); err != nil {
		t.Fatal(err)
	}
	c := NewClient(cfg)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if waiting.Add(1) == 8 {
				close(release)
			}
			<-release // all refused with the old token, as near together as can be
			errs <- c.HealthCheck(context.Background())
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("a request failed: %v", err)
		}
	}
	if refreshes.Load() != 1 || spent.Load() != 0 {
		t.Fatalf("refreshes %d, with a spent token %d; want 1 and 0", refreshes.Load(), spent.Load())
	}
	if cfg.GetDeviceToken() != "nos_dt_2" || cfg.GetRefreshToken() != "nos_rt_2" {
		t.Fatalf("kept %s, %s", cfg.GetDeviceToken(), cfg.GetRefreshToken())
	}
}
