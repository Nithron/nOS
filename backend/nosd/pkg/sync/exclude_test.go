package sync

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// The clients' vectors (clients/sync-core/exclude): both sides match a path
// the same way and keep the same default list (pre-v1 #81).
func TestExcludeVectors(t *testing.T) {
	b, err := os.ReadFile("../../../../clients/sync-core/exclude/testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Defaults []string
		Cases    []struct {
			Path     string
			Patterns []string
			Want     bool
		}
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Cases) < 20 {
		t.Fatalf("only %d cases", len(v.Cases))
	}
	for _, c := range v.Cases {
		if got := matchExclude(c.Path, c.Patterns); got != c.Want {
			t.Errorf("%q against %q: %v, want %v", c.Path, c.Patterns, got, c.Want)
		}
	}
	if d := DefaultChangeTrackerConfig().ExcludePatterns; !slices.Equal(d, v.Defaults) {
		t.Fatalf("the server's defaults %q, the vectors' %q", d, v.Defaults)
	}
}
