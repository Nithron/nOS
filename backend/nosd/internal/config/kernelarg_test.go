package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryModeFromTheKernelCommandLine(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cmdline")
	old := procCmdline
	procCmdline = p
	t.Cleanup(func() { procCmdline = old })
	t.Setenv("NOS_RECOVERY", "")
	_ = os.Unsetenv("NOS_RECOVERY")

	for cmdline, want := range map[string]bool{
		"BOOT_IMAGE=/vmlinuz root=UUID=x ro quiet\n":                false,
		"BOOT_IMAGE=/vmlinuz root=UUID=x ro quiet nos.recovery=1\n": true,
		"BOOT_IMAGE=/vmlinuz nos.recovery=0\n":                      false,
		"BOOT_IMAGE=/vmlinuz xnos.recovery=1 nos.recoveryx=1\n":     false,
	} {
		if err := os.WriteFile(p, []byte(cmdline), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := FromEnv().RecoveryMode; got != want {
			t.Errorf("%q: recovery mode %v, want %v", cmdline, got, want)
		}
	}
}
