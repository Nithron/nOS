package server

import (
	"encoding/json"
	"net/url"
	"os/exec"
	"reflect"
	"testing"
	"time"
)

type schemaInner struct {
	N int `json:"n"`
}

type schemaEmbedded struct {
	Lifted string `json:"lifted"`
	Shadow string `json:"name"` // the outer struct's name wins
}

type schemaSample struct {
	schemaEmbedded
	Name     string            `json:"name"`
	Opt      string            `json:"opt,omitempty"`
	Ptr      *schemaInner      `json:"ptr"`
	List     []schemaInner     `json:"list"`
	Map      map[string]int    `json:"map"`
	When     time.Time         `json:"when"`
	Raw      json.RawMessage   `json:"raw"`
	Any      any               `json:"any"`
	Bytes    []byte            `json:"bytes"`
	Quoted   int               `json:"quoted,string"`
	Skipped  string            `json:"-"`
	unexport string            //nolint:unused // left out by encoding/json
	Untagged bool              //nolint:revive // named by its field name
	Nested   struct{ A int }   `json:"nested"`
	Self     *schemaSample     `json:"self,omitempty"`
	Fixed    [2]uint8          `json:"fixed"`
	Strings  map[string][]bool `json:"strings,omitempty"`
}

// Every value encoding/json writes for a type passes the type's schema: the
// zero value (nil slices and maps are null) and a filled one.
func TestSchemaMatchesEncodingJSON(t *testing.T) {
	g := newSchemaGen()
	s := g.schemaOf(reflect.TypeOf(schemaSample{}))
	filled := schemaSample{
		schemaEmbedded: schemaEmbedded{Lifted: "l"},
		Name:           "n", Opt: "o", Ptr: &schemaInner{1}, List: []schemaInner{{2}}, Map: map[string]int{"a": 1},
		When: time.Now(), Raw: json.RawMessage(`{"x":[1]}`), Any: []any{1, "a"}, Bytes: []byte("hi"), Quoted: 7,
		Untagged: true, Self: &schemaSample{Name: "inner"}, Strings: map[string][]bool{"x": {true}},
	}
	for name, v := range map[string]any{"zero": schemaSample{}, "filled": filled, "pointer": &filled, "list": []schemaSample{filled}} {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := validateJSON(g.defs, g.schemaOf(reflect.TypeOf(v)), data); err != nil {
			t.Errorf("%s: %v\n%s", name, err, data)
		}
	}

	def := g.defs["schemaSample"]
	props := def["properties"].(map[string]any)
	for _, gone := range []string{"Skipped", "unexport", "-"} {
		if _, ok := props[gone]; ok {
			t.Errorf("%s is in the schema", gone)
		}
	}
	for _, want := range []string{"lifted", "Untagged", "name"} {
		if _, ok := props[want]; !ok {
			t.Errorf("%s is missing", want)
		}
	}
	req := def["required"].([]string)
	if contains(req, "opt") || contains(req, "self") || !contains(req, "name") || !contains(req, "ptr") {
		t.Errorf("required: %v", req)
	}
	_ = s
}

// A wrong value fails: the check is not a pass-through.
func TestSchemaRefusesAWrongShape(t *testing.T) {
	g := newSchemaGen()
	s := g.schemaOf(reflect.TypeOf(schemaInner{}))
	for _, bad := range []string{`{"n":"one"}`, `{}`, `[1]`, `null`} {
		if validateJSON(g.defs, s, []byte(bad)) == nil {
			t.Errorf("%s passed", bad)
		}
	}
}

// Two types of one name from different packages get different names.
func TestSchemaNameClash(t *testing.T) {
	g := newSchemaGen()
	a := g.component(reflect.TypeOf(url.Error{}))
	b := g.component(reflect.TypeOf(exec.Error{}))
	if a != "Error" || b != "ExecError" || g.component(reflect.TypeOf(url.Error{})) != "Error" {
		t.Fatalf("%q %q", a, b)
	}
}
