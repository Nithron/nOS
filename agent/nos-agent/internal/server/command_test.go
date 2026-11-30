package server

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// No command runs without a time limit (pre-v1 #53: 44 calls used
// exec.Command, so a hung btrfs, smartctl or docker held the request, and
// nosd's, for ever). They go through boundedCommand and its run helpers;
// exec.CommandContext calls each sit under a context.WithTimeout.
func TestEveryCommandHasATimeLimit(t *testing.T) {
	_ = filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		b, _ := os.ReadFile(path)
		for i, line := range strings.Split(string(b), "\n") {
			if strings.Contains(line, "exec.Command(") {
				t.Errorf("%s:%d runs a command without a time limit: %s", path, i+1, strings.TrimSpace(line))
			}
		}
		return nil
	})
}

// boundedCommand sets a deadline and kills a command that overruns it.
func TestBoundedCommandStopsAtItsDeadline(t *testing.T) {
	cmd, cancel := boundedCommand(context.Background(), 200*time.Millisecond, "sleep", "10")
	defer cancel()
	start := time.Now()
	err := cmd.Run()
	if err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("sleep 10 with a 200 ms limit: err %v after %v", err, time.Since(start))
	}
	if _, err := runCombined(quickTimeout, "true"); err != nil {
		t.Fatalf("true: %v", err)
	}
}
