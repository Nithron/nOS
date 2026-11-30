package engine

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
	"nos/clients/sync-core/watcher"
)

// An engine that can't reach the server at start (offline at login) tries
// again until it can, instead of giving up for good (pre-v1 #74: the
// daemon exited and the desktop app never synced until restarted).
func TestStartRetriesUntilTheServerAnswers(t *testing.T) {
	old := startRetryDelays
	startRetryDelays = []time.Duration{10 * time.Millisecond}
	t.Cleanup(func() { startRetryDelays = old })

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) <= 3 { // the network isn't up yet
			http.Error(w, "unreachable", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/sync/shares" {
			_, _ = w.Write([]byte(`{"shares":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()

	r := newRemoteDeleteEnv(t)
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = cfg.Update(func(c *config.Config) {
		c.ServerURL, c.DeviceToken, c.SyncFolder = srv.URL, "nos_dt_x", t.TempDir()
	})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	e := r.e
	e.cfg, e.ctx, e.cancel = cfg, ctx, cancel
	e.apiClient, e.webdav = api.NewClient(cfg), api.NewWebDAVClient(cfg)
	e.watchers = map[string]*watcher.Watcher{}

	if err := e.StartRetrying(); err != nil {
		t.Fatalf("StartRetrying: %v", err)
	}
	if e.GetState() == StateError || calls.Load() < 4 {
		t.Fatalf("state %v after %d requests", e.GetState(), calls.Load())
	}
}

// Not paired is not retried, and a stop ends the retrying.
func TestStartRetryingStops(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	cfg, _ := config.LoadFrom(filepath.Join(t.TempDir(), "c.json"))
	ctx, cancel := context.WithCancel(context.Background())
	e := r.e
	e.cfg, e.ctx, e.cancel = cfg, ctx, cancel
	e.apiClient = api.NewClient(cfg)
	if err := e.StartRetrying(); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("not paired: %v", err)
	}

	_ = cfg.Update(func(c *config.Config) { c.ServerURL, c.DeviceToken = "http://127.0.0.1:1", "nos_dt_x" })
	e.apiClient = api.NewClient(cfg)
	done := make(chan error, 1)
	go func() { done <- e.StartRetrying() }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("started without a server")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still retrying after the stop")
	}
}
