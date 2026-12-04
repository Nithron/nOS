package server

// The body types of every operation (pre-v1 F-15, D-22). Each area lists
// its operations in apitypes_<area>.go; the OpenAPI document's schemas are
// reflected from these types, and with NOS_API_CHECK=1 nosd checks real
// requests and responses against them. A handler decodes and writes the
// same named types the table names.

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"nos/backend/nosd/pkg/httpx"
)

// opTypes names an operation's bodies.
type opTypes struct {
	// In is the request body: a value of its type, or nil for none.
	In any
	// Out is the success response's body: a value of its type, nil for
	// none (a 204), or notJSON.
	Out any
	// Status is the success status; 0 is 200.
	Status int
	// Free says why a body is free-form JSON, where In or Out is
	// json.RawMessage or map[string]any: the schema then checks nothing.
	Free string
}

// notJSON is a body that isn't JSON: a file, an event stream, CSV.
type notJSON struct {
	ContentType string
}

// ErrorResponse is every error's body (docs/api/versioning-and-errors.md).
type ErrorResponse struct {
	Error httpx.ErrorPayload `json:"error"`
}

// okResponse is the body of an action with nothing else to say.
type okResponse struct {
	OK bool `json:"ok"`
}

var apiTypes = map[string]opTypes{}

func opKey(method, path string) string { return method + " " + path }

// describe records an operation's bodies; each area calls it from init.
func describe(method, path string, t opTypes) {
	k := opKey(method, path)
	if _, dup := apiTypes[k]; dup {
		panic("apitypes: described twice: " + k)
	}
	apiTypes[k] = t
}

func (t opTypes) status() int {
	switch {
	case t.Status != 0:
		return t.Status
	case t.Out == nil:
		return http.StatusNoContent
	}
	return http.StatusOK
}

// apiSchemas reflects the table's types: responses first, so a type also
// sent by clients gets its request schema under another name.
type apiSchemas struct {
	out, in *schemaGen
}

func newAPISchemas() apiSchemas {
	out := newSchemaGen()
	out.schemaOf(reflect.TypeOf(ErrorResponse{}))
	for _, t := range apiTypes {
		if isJSONBody(t.Out) {
			out.schemaOf(reflect.TypeOf(t.Out))
		}
	}
	return apiSchemas{out: out, in: requestGen(out)}
}

// defs is every component, both sides'.
func (s apiSchemas) defs() map[string]map[string]any {
	all := make(map[string]map[string]any, len(s.out.defs)+len(s.in.defs))
	for k, v := range s.out.defs {
		all[k] = v
	}
	for k, v := range s.in.defs {
		all[k] = v
	}
	return all
}

// addBodies adds an operation's request body and responses to op.
func addBodies(s apiSchemas, op map[string]any, t opTypes) {
	if t.In != nil {
		op["requestBody"] = map[string]any{"required": true, "content": bodyContent(s.in, t.In)}
	}
	g := s.out
	ok := map[string]any{"description": http.StatusText(t.status())}
	if t.Out != nil {
		ok["content"] = bodyContent(g, t.Out)
	}
	if t.Free != "" {
		ok["description"] = ok["description"].(string) + ". " + t.Free
	}
	op["responses"] = map[string]any{
		fmt.Sprint(t.status()): ok,
		"default": map[string]any{
			"description": "An error (docs/api/versioning-and-errors.md).",
			"content":     map[string]any{"application/json": map[string]any{"schema": g.schemaOf(reflect.TypeOf(ErrorResponse{}))}},
		},
	}
}

func bodyContent(g *schemaGen, v any) map[string]any {
	if nj, ok := v.(notJSON); ok {
		return map[string]any{nj.ContentType: map[string]any{}}
	}
	return map[string]any{"application/json": map[string]any{"schema": g.schemaOf(reflect.TypeOf(v))}}
}

// undescribed lists routes with no entry, and entries with no route.
func undescribed(routes []APIRoute) (missing, stale []string) {
	served := map[string]bool{}
	for _, rt := range routes {
		if strings.Contains(rt.Path, "*") {
			continue
		}
		k := opKey(rt.Method, rt.Path)
		served[k] = true
		if _, ok := apiTypes[k]; !ok {
			missing = append(missing, k)
		}
	}
	for k := range apiTypes {
		if !served[k] {
			stale = append(stale, k)
		}
	}
	return missing, stale
}
