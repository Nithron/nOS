package pools

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"nos/backend/nosd/pkg/shell"
)

// No Btrfs mounted is no pools; findmnt failing any other way is an error,
// not an empty list (pre-v1 #30).
func TestListPoolsFailures(t *testing.T) {
	old := runFindmnt
	t.Cleanup(func() { runFindmnt = old })

	runFindmnt = func(context.Context) (shell.Result, error) {
		return shell.Result{Code: 1}, &exec.ExitError{}
	}
	if got, err := ListPools(context.Background()); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("nothing mounted: %v %v", got, err)
	}
	for name, fail := range map[string]func(context.Context) (shell.Result, error){
		"timeout":   func(context.Context) (shell.Result, error) { return shell.Result{Code: -1}, shell.ErrTimeout },
		"not found": func(context.Context) (shell.Result, error) { return shell.Result{Code: -1}, exec.ErrNotFound },
		"exit 2": func(context.Context) (shell.Result, error) {
			return shell.Result{Code: 2, Stderr: []byte("bad")}, errors.New("exit status 2")
		},
	} {
		runFindmnt = fail
		if _, err := ListPools(context.Background()); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
