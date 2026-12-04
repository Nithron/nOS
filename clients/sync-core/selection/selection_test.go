package selection

import (
	"reflect"
	"testing"
)

func TestNormalize(t *testing.T) {
	got := Normalize([]string{"/Photos/2024/", "Photos", "Docs/../Docs/Work", "", "..", `Music\Live`, "Docs/Work/Old"})
	want := []string{"Docs/Work", "Music/Live", "Photos"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestInScope(t *testing.T) {
	sel := []string{"Docs/Work", "Photos"}
	for _, c := range []struct {
		rel   string
		isDir bool
		want  bool
	}{
		{"readme.txt", false, true},        // a file at the root
		{".", true, true},                  // the share itself, as filepath.Rel names it
		{"./readme.txt", false, true},      // a file at the root, written so
		{"", true, true},                   // the share itself
		{"Docs", true, true},               // above a chosen folder
		{"Docs/notes.txt", false, false},   // in a folder above, not chosen
		{"Docs/Work", true, true},          // chosen
		{"Docs/Work/a/b.txt", false, true}, // inside
		{"Docs/Workshop", true, false},     // a name that only starts the same
		{"Music", true, false},             // not chosen
		{"Music/x.mp3", false, false},
		{"Photos/2024/x.jpg", false, true},
	} {
		if got := InScope(sel, c.rel, c.isDir); got != c.want {
			t.Errorf("%s (dir %v): %v", c.rel, c.isDir, got)
		}
	}
	if !InScope(nil, "Anything/at/all", false) {
		t.Fatal("no selection: all of it")
	}
}

func TestAdded(t *testing.T) {
	for _, c := range []struct {
		old, next, want []string
	}{
		{nil, nil, nil},
		{[]string{"Docs"}, nil, []string{""}},
		{nil, []string{"Docs"}, nil},
		{[]string{"Docs"}, []string{"Docs", "Photos"}, []string{"Photos"}},
		{[]string{"Docs/Work"}, []string{"Docs"}, []string{"Docs"}},
		{[]string{"Docs"}, []string{"Docs/Work"}, nil},
	} {
		got := Added(c.old, c.next)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v -> %v: %v, want %v", c.old, c.next, got, c.want)
		}
	}
}
