package main

import (
	"os"
	"syscall"
	"testing"

	"nos/backend/nosd/internal/config"
)

// Each SIGHUP loads and applies the configuration; the reload keeps it in its
// own variable, so the caller's configuration (read at shutdown) is never
// written while it runs (pre-v1 #44: the reload assigned main's cfg, a data
// race with shutdown that the race detector reports).
func TestReloadOnHUPAppliesEachLoad(t *testing.T) {
	start := config.Config{CORSOrigin: "https://start"}
	origins := []string{"https://one", "https://two"}
	n := 0
	load := func() config.Config {
		c := config.Config{CORSOrigin: origins[n]}
		n++
		return c
	}
	var applied []string
	apply := func(c config.Config) { applied = append(applied, c.CORSOrigin) }

	hup := make(chan os.Signal)
	done := make(chan config.Config)
	go func() { done <- reloadOnHUP(hup, start, load, apply) }()
	hup <- syscall.SIGHUP
	hup <- syscall.SIGHUP
	close(hup)
	last := <-done

	if len(applied) != 2 || applied[0] != "https://one" || applied[1] != "https://two" {
		t.Fatalf("applied %v", applied)
	}
	if last.CORSOrigin != "https://two" || start.CORSOrigin != "https://start" {
		t.Fatalf("last %q, start %q", last.CORSOrigin, start.CORSOrigin)
	}
}
