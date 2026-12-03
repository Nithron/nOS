package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseSmartctlJSON_ATA(t *testing.T) {
	b, err := os.ReadFile("testdata/smart_ata.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	sum := parseSmartctlJSON(b)
	if sum.Passed == nil || *sum.Passed != true {
		t.Fatalf("expected passed=true: %+v", sum)
	}
	if sum.TemperatureC == nil || *sum.TemperatureC != 35 {
		t.Fatalf("expected temp 35C, got %+v", sum)
	}
	if sum.PowerOnHours == nil || *sum.PowerOnHours != 1234 {
		t.Fatalf("expected poh 1234, got %+v", sum)
	}
	if sum.Reallocated == nil || *sum.Reallocated != 0 {
		t.Fatalf("expected reallocated 0, got %+v", sum)
	}
}

func TestParseSmartctlJSON_NVMe(t *testing.T) {
	b, err := os.ReadFile("testdata/smart_nvme.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	sum := parseSmartctlJSON(b)
	if sum.Passed == nil || *sum.Passed != true {
		t.Fatalf("expected passed=true: %+v", sum)
	}
	if sum.TemperatureC == nil || *sum.TemperatureC != 45 {
		t.Fatalf("expected temp 45C, got %+v", sum)
	}
	if sum.MediaErrors == nil || *sum.MediaErrors != 1 {
		t.Fatalf("expected media_errors 1, got %+v", sum)
	}
}

// A failing disk: SMART says so, and its last self-test failed (F-2).
func TestParseSmartctlJSON_FailingATA(t *testing.T) {
	b, err := os.ReadFile("testdata/smart_ata_failing.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := parseSmartctlJSON(b)
	if sum.Passed == nil || *sum.Passed || sum.Reallocated == nil || *sum.Reallocated != 1872 || sum.LastSelfTest != "failed" {
		t.Fatalf("got %+v", sum)
	}
}

func TestLastSelfTest(t *testing.T) {
	ata := func(v int) map[string]any {
		return map[string]any{"ata_smart_self_test_log": map[string]any{"standard": map[string]any{
			"table": []any{map[string]any{"status": map[string]any{"value": float64(v)}}}}}}
	}
	nvme := func(v int) map[string]any {
		return map[string]any{"nvme_self_test_log": map[string]any{
			"table": []any{map[string]any{"self_test_result": map[string]any{"value": float64(v)}}}}}
	}
	for _, c := range []struct {
		name string
		m    map[string]any
		want string
	}{
		{"ata ok", ata(0), "passed"},
		{"ata read failure, 90% left", ata(0x79), "failed"},
		{"ata electrical failure", ata(0x50), "failed"},
		{"ata aborted by host", ata(0x10), "aborted"},
		{"ata interrupted by reset", ata(0x20), "aborted"},
		{"ata running, 90% left", ata(0xF9), ""},
		{"nvme ok", nvme(0), "passed"},
		{"nvme aborted", nvme(3), "aborted"},
		{"nvme failed segment", nvme(7), "failed"},
		{"nvme unused entry", nvme(15), ""},
		{"no log", map[string]any{}, ""},
	} {
		if got := lastSelfTest(c.m); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// smartctl's exit status is a bit mask: the disk's own state (here 136:
// failing, self-test log errors) comes with complete output and is read;
// failing to open the device (bit 1) is an error (pre-v1 found 140).
func TestSmartctlExitStatusBits(t *testing.T) {
	dir := t.TempDir()
	fixture, _ := filepath.Abs("testdata/smart_ata_failing.json")
	script := "#!/bin/sh\ncat " + fixture + "\nexit ${FAKE_SMARTCTL_EXIT}\n"
	if err := os.WriteFile(filepath.Join(dir, "smartctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_SMARTCTL_EXIT", "136")
	sum, err := smartForDevice("/dev/sda")
	if err != nil || sum.Passed == nil || *sum.Passed || sum.LastSelfTest != "failed" {
		t.Fatalf("a failing disk: %+v %v", sum, err)
	}
	t.Setenv("FAKE_SMARTCTL_EXIT", "2")
	if _, err := smartForDevice("/dev/sda"); err == nil {
		t.Fatal("a device smartctl couldn't open: no error")
	}
}
