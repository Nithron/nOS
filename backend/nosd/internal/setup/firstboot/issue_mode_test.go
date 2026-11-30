package firstboot

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The console banner holds the setup code: only its owner (nosd) and root
// (the login prompt shows it) may read it. It was world-readable, so any
// local user could read the code.
func TestBannerIsPrivate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "firstboot.issue")
	a := &IssueAnnouncer{Path: p, Addrs: func() []string { return []string{"192.0.2.10"} }}
	a.Announce(&State{OTP: "123456", IssuedAt: time.Now(), ExpiresAt: time.Now().Add(15 * time.Minute)})
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("banner mode %v, want 0600", info.Mode().Perm())
	}
}
