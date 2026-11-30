package server

import (
	"strings"
	"testing"
)

func quotaHost() *fakeSharesHost {
	return &fakeSharesHost{users: map[string]bool{}, groups: map[string]bool{}, files: map[string]string{}, active: map[string]bool{}, subvols: map[string]bool{"/srv/shares/Family": true}}
}

func ranWith(h *fakeSharesHost, prefix string) []string {
	var out []string
	for _, r := range h.ran {
		if strings.HasPrefix(r, prefix) {
			out = append(out, r)
		}
	}
	return out
}

func TestShareQuotaTurnsQuotasOnThenLimits(t *testing.T) {
	h := quotaHost()
	var warnings []string
	warn := func(f string, a ...any) { warnings = append(warnings, f) }
	applyShareQuota(h, applyShare{Name: "Family", Path: "/srv/shares/Family", QuotaBytes: 64 << 20}, warn)
	got := ranWith(h, "btrfs")
	want := []string{
		"btrfs qgroup show /srv/shares/Family",
		"btrfs quota enable --simple /srv/shares/Family",
		"btrfs qgroup limit 67108864 /srv/shares/Family",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") || len(warnings) != 0 {
		t.Fatalf("ran %v, warned %v", got, warnings)
	}
	// Quotas on already: just the limit; removing the quota lifts it.
	h.ran = nil
	applyShareQuota(h, applyShare{Name: "Family", Path: "/srv/shares/Family", QuotaBytes: 1 << 30}, warn)
	applyShareQuota(h, applyShare{Name: "Family", Path: "/srv/shares/Family"}, warn)
	if got := ranWith(h, "btrfs"); strings.Join(got, "|") != "btrfs qgroup show /srv/shares/Family|btrfs qgroup limit 1073741824 /srv/shares/Family|btrfs qgroup limit none /srv/shares/Family" {
		t.Fatalf("ran %v", got)
	}
}

func TestAQuotaOnAPlainFolderIsAWarning(t *testing.T) {
	h := quotaHost()
	var warnings []string
	applyShareQuota(h, applyShare{Name: "Old", Path: "/srv/old", QuotaBytes: 64 << 20}, func(f string, a ...any) { warnings = append(warnings, f) })
	if len(warnings) != 1 || len(ranWith(h, "btrfs")) != 0 {
		t.Fatalf("warned %v, ran %v", warnings, h.ran)
	}
}

func TestQuotaValidation(t *testing.T) {
	for _, q := range []int64{-1, 1000, 1 << 61} {
		req := SharesApplyRequest{Shares: []applyShare{{Name: "Family", Path: "/srv/shares/Family", QuotaBytes: q}}}
		if err := validateSharesApply(&req); err == nil {
			t.Errorf("quota %d accepted", q)
		}
	}
	req := SharesApplyRequest{Shares: []applyShare{{Name: "Family", Path: "/srv/shares/Family", QuotaBytes: 64 << 20}}}
	if err := validateSharesApply(&req); err != nil {
		t.Errorf("64 MiB refused: %v", err)
	}
}
