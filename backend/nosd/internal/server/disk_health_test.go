package server

import (
	"testing"

	"nos/backend/nosd/internal/disks"
)

func TestDiskHealthState(t *testing.T) {
	b := func(v bool) *bool { return &v }
	i := func(v int) *int { return &v }
	d := disks.Disk{Name: "sda", Path: "/dev/sda", Type: "disk", Model: "Example 4TB", SizeBytes: 4e12}
	for _, c := range []struct {
		name  string
		sum   *disks.SmartSummary
		state string
	}{
		{"no SMART data is unknown, not healthy", nil, "unknown"},
		{"passed", &disks.SmartSummary{Healthy: b(true), TempCelsius: i(34)}, "healthy"},
		{"failed", &disks.SmartSummary{Healthy: b(false)}, "critical"},
		{"media errors", &disks.SmartSummary{Healthy: b(true), MediaErrors: i(3)}, "critical"},
		{"reallocated sectors", &disks.SmartSummary{Healthy: b(true), Reallocated: i(8)}, "warning"},
		{"hot", &disks.SmartSummary{Healthy: b(true), TempCelsius: i(61)}, "warning"},
		{"last self-test failed, SMART still passed", &disks.SmartSummary{Healthy: b(true), LastSelfTest: "failed"}, "critical"},
		{"last self-test aborted", &disks.SmartSummary{Healthy: b(true), LastSelfTest: "aborted"}, "healthy"},
	} {
		got := diskHealthOf(d, c.sum)
		if got.State != c.state {
			t.Errorf("%s: state %q, want %q", c.name, got.State, c.state)
		}
		if c.sum == nil && got.Smart.Passed {
			t.Errorf("%s: reported passed", c.name)
		}
	}
}
