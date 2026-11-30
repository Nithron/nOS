package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"nos/backend/nosd/internal/config"
	"nos/backend/nosd/internal/ratelimit"
	"nos/backend/nosd/internal/server"
)

func main() {
	cfg := config.Load("/etc/nos/config.yaml")
	applyRuntimeConfig(cfg)
	ensureSecret(cfg.SecretPath)

	r, startBackground := server.NewServer(cfg)
	startBackground()

	// graceful shutdown context
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// First-boot setup code: until the first administrator exists, keep a
	// valid code and show it on the console, replacing it when it expires.
	fb := server.FirstBootManager(cfg)
	go fb.Run(ctx, 30*time.Second, func(err error) {
		server.Logger(cfg).Error().Str("event", "setup.otp.store").Err(err).Msg("first-boot setup code unavailable")
	})

	// stores to flush on shutdown
	rl := ratelimit.Open(cfg.RateLimitPath) // the router's store: flushed at shutdown

	srv := &http.Server{
		Addr:              cfg.Bind,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}

	server.Logger(cfg).Info().Msgf("nosd listening on http://%s", cfg.Bind)

	// SIGHUP hot reload (Unix only). Only SIGHUP: signal.Notify without a
	// signal list relays every signal, including the SIGURG the Go runtime
	// sends itself for preemption, so the config was reloaded constantly.
	if runtime.GOOS != "windows" {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGHUP)
		go reloadOnHUP(ch, cfg, func() config.Config { return config.Load("/etc/nos/config.yaml") }, applyRuntimeConfig)
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	select {
	case <-ctx.Done():
		start := time.Now()
		server.Logger(cfg).Info().Msg("shutdown: begin")
		t0 := time.Now()
		_ = rl.Flush()
		rlMs := time.Since(t0).Milliseconds()
		sdCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = srv.Shutdown(sdCtx)
		cancel()
		server.Logger(cfg).Info().Msgf("shutdown: http done; ratelimit=%dms total=%dms", rlMs, time.Since(start).Milliseconds())
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			server.Logger(cfg).Fatal().Err(err).Msg("server exited")
		}
	}
}

// reloadOnHUP loads the configuration on each signal from hup, applies it,
// and logs what changed, until hup is closed; it returns the last one. It
// keeps the configuration in its own variable: main's cfg, which shutdown
// reads, is never written (pre-v1 #44: the reload assigned it, a data race).
func reloadOnHUP(hup <-chan os.Signal, cur config.Config, load func() config.Config, apply func(config.Config)) config.Config {
	for range hup {
		next := load()
		apply(next)
		logConfigDiff(cur, next)
		cur = next
	}
	return cur
}

// applyRuntimeConfig applies the fields that can change while nosd runs.
func applyRuntimeConfig(c config.Config) {
	server.SetRuntimeCORSOrigin(c.CORSOrigin)
	server.SetRuntimeTrustProxy(c.TrustProxy)
	server.SetLogLevel(c.LogLevel)
}

func logConfigDiff(old, cur config.Config) {
	// minimal diff of hot-reloadable fields
	if old.CORSOrigin != cur.CORSOrigin {
		server.Logger(cur).Info().Str("event", "config.reload").Str("field", "cors.origin").Str("old", old.CORSOrigin).Str("new", cur.CORSOrigin).Msg("")
	}
	if old.TrustProxy != cur.TrustProxy {
		server.Logger(cur).Info().Str("event", "config.reload").Str("field", "trustProxy").Bool("old", old.TrustProxy).Bool("new", cur.TrustProxy).Msg("")
	}
	if old.LogLevel != cur.LogLevel {
		server.Logger(cur).Info().Str("event", "config.reload").Str("field", "logLevel").Str("old", old.LogLevel.String()).Str("new", cur.LogLevel.String()).Msg("")
	}
}

func ensureSecret(path string) {
	if path == "" {
		return
	}
	if _, err := os.Stat(path); err == nil {
		return
	}
	// create parent dirs
	if dir := dirOf(path); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return
	}
	_ = os.WriteFile(path, b, 0o600)
	fp := hex.EncodeToString(b)
	if len(fp) > 8 {
		fp = fp[:8]
	}
	fmt.Printf("generated secret key at %s (fp=%s)\n", path, fp)
}

func dirOf(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			if i == 0 {
				return "/"
			}
			return p[:i]
		}
	}
	return "."
}
