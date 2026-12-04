package server

// Schemas from Go types (pre-v1 F-15, D-22): what encoding/json writes for a
// type, as JSON Schema (the dialect of OpenAPI 3.1). A named struct becomes a
// component referred to by $ref; everything else is written inline.

import (
	"encoding"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/xeipuuv/gojsonschema"
)

var (
	timeType          = reflect.TypeOf(time.Time{})
	durationType      = reflect.TypeOf(time.Duration(0))
	rawMessageType    = reflect.TypeOf(json.RawMessage{})
	jsonMarshalerType = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
	textMarshalerType = reflect.TypeOf((*encoding.TextMarshaler)(nil)).Elem()
)

// schemaGen collects the components a set of types needs.
type schemaGen struct {
	defs  map[string]map[string]any
	names map[reflect.Type]string
	taken map[string]reflect.Type
	// request: the schemas of what clients send. Their fields are never
	// required: encoding/json leaves a missing field at its zero value,
	// and the handler decides what it needs.
	request bool
	// responseNames are the response side's components: a type on both
	// sides is <name>Request here.
	responseNames map[reflect.Type]string
}

func newSchemaGen() *schemaGen {
	return &schemaGen{defs: map[string]map[string]any{}, names: map[reflect.Type]string{}, taken: map[string]reflect.Type{}}
}

// requestGen makes the request side's schemas next to out's: its
// components never take a name out has.
func requestGen(out *schemaGen) *schemaGen {
	g := newSchemaGen()
	g.request = true
	g.responseNames = out.names
	for name, t := range out.taken {
		g.taken[name] = t
	}
	return g
}

// schemaOf is the schema of a value of type t as encoding/json writes it.
func (g *schemaGen) schemaOf(t reflect.Type) map[string]any {
	if t.Kind() == reflect.Pointer {
		return orNull(g.schemaOf(t.Elem()))
	}
	switch {
	case t == timeType:
		return map[string]any{"type": "string", "format": "date-time"}
	case t == rawMessageType:
		return map[string]any{}
	case t == durationType:
		return map[string]any{"type": "integer", "description": "nanoseconds"}
	case t.Implements(jsonMarshalerType) || reflect.PointerTo(t).Implements(jsonMarshalerType):
		return map[string]any{} // writes itself: any value
	case t.Implements(textMarshalerType) || reflect.PointerTo(t).Implements(textMarshalerType):
		return map[string]any{"type": "string"}
	}
	switch t.Kind() {
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return map[string]any{"type": "integer"}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return map[string]any{"type": "integer", "minimum": 0}
	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Interface:
		return map[string]any{}
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return orNull(map[string]any{"type": "string", "contentEncoding": "base64"})
		}
		return orNull(map[string]any{"type": "array", "items": g.schemaOf(t.Elem())}) // a nil slice is null
	case reflect.Array:
		return map[string]any{"type": "array", "items": g.schemaOf(t.Elem()), "minItems": t.Len(), "maxItems": t.Len()}
	case reflect.Map:
		return orNull(map[string]any{"type": "object", "additionalProperties": g.schemaOf(t.Elem())}) // a nil map is null
	case reflect.Struct:
		if t.Name() == "" {
			return g.structSchema(t)
		}
		return map[string]any{"$ref": "#/components/schemas/" + g.component(t)}
	}
	return map[string]any{} // channels and functions aren't written
}

// component names t's schema and makes it once.
func (g *schemaGen) component(t reflect.Type) string {
	if name, ok := g.names[t]; ok {
		return name
	}
	name := t.Name()
	if out, ok := g.responseNames[t]; ok {
		name = out + "Request"
	} else if other, ok := g.taken[name]; ok && other != t {
		name = exportedName(lastSegment(t.PkgPath())) + name
	}
	g.names[t] = name
	g.taken[name] = t
	g.defs[name] = map[string]any{} // a placeholder, for types that refer to themselves
	g.defs[name] = g.structSchema(t)
	return name
}

func (g *schemaGen) structSchema(t reflect.Type) map[string]any {
	props := map[string]any{}
	var required []string
	g.addFields(t, props, &required, map[string]bool{})
	sort.Strings(required)
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

// addFields adds t's fields as encoding/json writes them: tagged names,
// embedded structs' fields lifted unless the outer struct has the name.
func (g *schemaGen) addFields(t reflect.Type, props map[string]any, required *[]string, seen map[string]bool) {
	var embedded []reflect.Type
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		ft := f.Type
		if f.Anonymous && name == "" {
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				embedded = append(embedded, ft)
				continue
			}
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		s := g.schemaOf(ft)
		if hasOpt(opts, "string") {
			s = map[string]any{"type": "string"}
		}
		props[name] = s
		if !g.request && !hasOpt(opts, "omitempty") && !hasOpt(opts, "omitzero") {
			*required = append(*required, name)
		}
	}
	for _, e := range embedded {
		g.addFields(e, props, required, seen)
	}
}

func hasOpt(opts, want string) bool {
	for _, o := range strings.Split(opts, ",") {
		if o == want {
			return true
		}
	}
	return false
}

// orNull allows null besides s.
func orNull(s map[string]any) map[string]any {
	if _, already := s["type"].([]string); already {
		return s // a pointer to a slice or map: null is in already
	}
	if typ, ok := s["type"].(string); ok {
		out := make(map[string]any, len(s))
		for k, v := range s {
			out[k] = v
		}
		out["type"] = []string{typ, "null"}
		return out
	}
	if len(s) == 0 {
		return s // any value already
	}
	return map[string]any{"anyOf": []any{s, map[string]any{"type": "null"}}}
}

func lastSegment(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func exportedName(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// validateJSON checks data against schema, whose $refs point into defs.
func validateJSON(defs map[string]map[string]any, schema map[string]any, data []byte) error {
	root := map[string]any{"components": map[string]any{"schemas": defs}}
	for k, v := range schema {
		root[k] = v
	}
	res, err := gojsonschema.Validate(gojsonschema.NewGoLoader(root), gojsonschema.NewBytesLoader(data))
	if err != nil {
		return err
	}
	if res.Valid() {
		return nil
	}
	msgs := make([]string, 0, len(res.Errors()))
	for _, e := range res.Errors() {
		msgs = append(msgs, e.String())
	}
	return errors.New(strings.Join(msgs, "; "))
}
