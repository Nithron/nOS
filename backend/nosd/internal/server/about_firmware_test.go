package server

import (
	"os"
	"path/filepath"
	"testing"
)

// How the machine booted, from /sys: BIOS, UEFI, and UEFI with Secure Boot
// on (pre-v1 #23; the ISO install test checks it in each mode).
func TestFirmwareMode(t *testing.T) {
	efivars := func(t *testing.T, sb []byte) string {
		sys := t.TempDir()
		dir := filepath.Join(sys, "firmware", "efi", "efivars")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if sb != nil {
			// 4 bytes of attributes, then the value.
			if err := os.WriteFile(filepath.Join(dir, secureBootVar), sb, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return sys
	}
	for _, c := range []struct {
		name     string
		sys      string
		firmware string
		sb       bool
	}{
		{"bios", t.TempDir(), "bios", false},
		{"uefi, no SecureBoot variable", efivars(t, nil), "uefi", false},
		{"uefi, Secure Boot off", efivars(t, []byte{6, 0, 0, 0, 0}), "uefi", false},
		{"uefi, Secure Boot on", efivars(t, []byte{6, 0, 0, 0, 1}), "uefi", true},
		{"uefi, a short variable", efivars(t, []byte{6, 0, 0, 0}), "uefi", false},
	} {
		fw, sb := firmwareMode(c.sys)
		if fw != c.firmware || sb != c.sb {
			t.Errorf("%s: %q %v, want %q %v", c.name, fw, sb, c.firmware, c.sb)
		}
	}
}
