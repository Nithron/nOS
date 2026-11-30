package exclude

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

type vectors struct {
	Defaults []string
	Cases    []struct {
		Path     string
		Patterns []string
		Want     bool
	}
}

func loadVectors(t *testing.T) vectors {
	t.Helper()
	b, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Cases) < 20 {
		t.Fatalf("only %d cases", len(v.Cases))
	}
	return v
}

// The vectors nosd is tested with too (pre-v1 #81: the client and the
// server matched paths differently and kept different lists).
func TestMatchVectors(t *testing.T) {
	for _, c := range loadVectors(t).Cases {
		if got := Match(c.Path, c.Patterns); got != c.Want {
			t.Errorf("%q against %q: %v, want %v", c.Path, c.Patterns, got, c.Want)
		}
	}
}

// The client's copy of the default list is the server's.
func TestDefaultsAreTheServers(t *testing.T) {
	if v := loadVectors(t); !slices.Equal(Defaults, v.Defaults) {
		t.Fatalf("Defaults %q, the vectors' %q", Defaults, v.Defaults)
	}
}

// The patterns a share's files are matched with: the share's list (the
// defaults from an older server that sends none), the user's own, the
// client's working files.
func TestForShare(t *testing.T) {
	got := ForShare([]string{"*.iso"}, []string{"node_modules"})
	if !Match("a/b.iso", got) || !Match("x/node_modules/y.js", got) || !Match("a.txt.nstmp", got) || Match("a/.git/HEAD", got) {
		t.Fatalf("with the share's list: %q", got)
	}
	got = ForShare(nil, nil)
	if !Match("a/.git/HEAD", got) || !Match("b.nstmp", got) {
		t.Fatalf("from an older server: %q", got)
	}
}
