package engine

import (
	"encoding/json"
	"os"
	"testing"
)

// The vectors the phone app's decide.ts is tested with too.
func TestDecideVectors(t *testing.T) {
	b, err := os.ReadFile("testdata/decisions.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct {
			Name                string
			BaseLocal           string `json:"base_local"`
			BaseRemote          string `json:"base_remote"`
			Local, Remote, Want string
		}
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) < 10 {
		t.Fatalf("only %d cases", len(f.Cases))
	}
	for _, c := range f.Cases {
		got := Decide(Sides{BaseLocal: c.BaseLocal, BaseRemote: c.BaseRemote, Local: c.Local, Remote: c.Remote})
		if string(got) != c.Want {
			t.Errorf("%s: got %s, want %s", c.Name, got, c.Want)
		}
	}
}
