package server

import (
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/internal/config"
)

// servedRoutes is every route nosd serves, recovery mode's too.
func servedRoutes(t *testing.T) []APIRoute {
	t.Helper()
	e := newLoginEnv(t, false)
	routes := ListRoutes(e.r.(*chi.Mux))
	t.Setenv("NOS_RECOVERY", "1")
	seen := map[APIRoute]bool{}
	for _, rt := range routes {
		seen[rt] = true
	}
	for _, rt := range ListRoutes(NewRouter(config.FromEnv()).(*chi.Mux)) {
		if !seen[rt] {
			routes = append(routes, rt)
		}
	}
	return routes
}

// Every operation names its bodies (F-15): a new route without an entry in
// apitypes_<area>.go fails here, and so does an entry for a route that's
// gone.
func TestEveryOperationIsDescribed(t *testing.T) {
	missing, stale := undescribed(servedRoutes(t))
	sort.Strings(missing)
	sort.Strings(stale)
	if len(missing) > 0 {
		t.Errorf("%d operations have no entry in apitypes_<area>.go:\n%s", len(missing), strings.Join(missing, "\n"))
	}
	if len(stale) > 0 {
		t.Errorf("entries for routes nosd doesn't serve:\n%s", strings.Join(stale, "\n"))
	}
}

// Every type in the table reflects into a schema, and a free-form body says
// why.
func TestDescribedTypesReflect(t *testing.T) {
	s := newAPISchemas()
	for k, op := range apiTypes {
		doc := map[string]any{}
		addBodies(s, doc, op)
		if op.Free == "" && (isFree(op.In) || isFree(op.Out)) {
			t.Errorf("%s: a free-form body without a reason (Free)", k)
		}
	}
}

func isFree(v any) bool {
	switch v.(type) {
	case map[string]any, []byte:
		return true
	}
	return false
}
