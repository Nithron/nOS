package apitokens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	return New(filepath.Join(t.TempDir(), "api-tokens.json"))
}

func TestCreateVerifyRevoke(t *testing.T) {
	s := newStore(t)
	tok, value, err := s.Create("nAI", []string{"shares:read", "pools:read", "shares:read"}, "30d", "u1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(value, Prefix) || len(value) < len(Prefix)+40 {
		t.Fatalf("value %q", value)
	}
	if strings.Join(tok.Scopes, ",") != "shares:read,pools:read" {
		t.Fatalf("scopes %v", tok.Scopes)
	}
	raw, _ := os.ReadFile(s.path)
	if strings.Contains(string(raw), value) || strings.Contains(string(raw), strings.TrimPrefix(value, Prefix)) {
		t.Fatal("the secret is stored")
	}
	if fi, _ := os.Stat(s.path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
	got, err := s.Verify(value, "192.0.2.7")
	if err != nil || got.ID != tok.ID || got.LastUsedIP != "192.0.2.7" || got.LastUsedAt == nil {
		t.Fatalf("verify: %+v %v", got, err)
	}
	if _, err := s.Verify(value+"x", "192.0.2.7"); err != ErrInvalid {
		t.Fatalf("a wrong value: %v", err)
	}
	if err := s.Revoke(tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Verify(value, "192.0.2.7"); err != ErrInvalid {
		t.Fatalf("after revoke: %v", err)
	}
	if err := s.Revoke(tok.ID); err != ErrNotFound {
		t.Fatalf("revoke twice: %v", err)
	}
}

func TestExpiredTokenIsRefused(t *testing.T) {
	s := newStore(t)
	_, value, err := s.Create("cron", []string{"backups:read"}, "1d", "u1")
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	if _, err := s.Verify(value, "192.0.2.1"); err != ErrInvalid {
		t.Fatalf("expired: %v", err)
	}
}

func TestCreateRefusesBadInput(t *testing.T) {
	s := newStore(t)
	for _, c := range []struct {
		name, expiry string
		scopes       []string
	}{
		{"", "", []string{"shares:read"}},
		{"x", "", nil},
		{"x", "", []string{"users:write"}},
		{"x", "", []string{"shares:admin"}},
		{"x", "10x", []string{"shares:read"}},
		{"x", "9y", []string{"shares:read"}},
		{"a/b", "", []string{"shares:read"}},
	} {
		if _, _, err := s.Create(c.name, c.scopes, c.expiry, "u1"); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
}

// A use is kept at once; the file is written at most once a minute.
func TestLastUseIsWrittenAtMostOnceAMinute(t *testing.T) {
	s := newStore(t)
	_, value, _ := s.Create("a", []string{"apps:read"}, "", "u1")
	start := time.Now()
	s.now = func() time.Time { return start }
	if _, err := s.Verify(value, "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return start.Add(10 * time.Second) }
	got, _ := s.Verify(value, "192.0.2.2")
	if got.LastUsedIP != "192.0.2.2" {
		t.Fatalf("in memory: %+v", got)
	}
	disk := New(s.path)
	ts, _ := disk.List()
	if ts[0].LastUsedIP != "192.0.2.1" {
		t.Fatalf("written within the minute: %+v", ts[0])
	}
	s.now = func() time.Time { return start.Add(61 * time.Second) }
	_, _ = s.Verify(value, "192.0.2.3")
	disk = New(s.path)
	ts, _ = disk.List()
	if ts[0].LastUsedIP != "192.0.2.3" {
		t.Fatalf("not written after a minute: %+v", ts[0])
	}
}
