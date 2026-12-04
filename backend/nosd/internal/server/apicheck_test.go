package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

type checkIn struct {
	Name string `json:"name"`
	Size int    `json:"size"`
}

type checkOut struct {
	ID string `json:"id"`
}

// The check reports a response, status or error body that isn't what the
// table says, and accepts a request that leaves fields out (F-15).
func TestAPICheckReportsMismatches(t *testing.T) {
	const path = "/api/v1/check-test/{id}"
	describe("POST", path, opTypes{In: checkIn{}, Out: checkOut{}, Status: http.StatusCreated})
	t.Cleanup(func() { delete(apiTypes, opKey("POST", path)) })
	takeAPIMismatches()

	r := chi.NewRouter()
	c := newAPIChecker(r, nil)
	r.Use(c.middleware)
	var answer func(w http.ResponseWriter)
	r.Post(path, func(w http.ResponseWriter, _ *http.Request) { answer(w) })
	call := func(body string, a func(w http.ResponseWriter)) []string {
		answer = a
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/v1/check-test/7", strings.NewReader(body)))
		return takeAPIMismatches()
	}
	json := func(status int, body string) func(w http.ResponseWriter) {
		return func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
	}

	if got := call(`{"name":"a"}`, json(201, `{"id":"x"}`)); len(got) != 0 {
		t.Fatalf("a right exchange (a field left out of the request): %v", got)
	}
	for name, tc := range map[string]struct {
		body string
		a    func(w http.ResponseWriter)
		want string
	}{
		"response":   {`{}`, json(201, `{"id":7}`), "the response"},
		"status":     {`{}`, json(200, `{"id":"x"}`), "answered 200"},
		"request":    {`{"size":"big"}`, json(201, `{"id":"x"}`), "the request"},
		"error body": {`{}`, json(400, `{"error":"plain words"}`), "error body"},
	} {
		got := call(tc.body, tc.a)
		if len(got) != 1 || !strings.Contains(got[0], tc.want) {
			t.Errorf("%s: %v", name, got)
		}
	}
	// An error body of the right shape, and a request refused, are fine.
	if got := call(`{"size":"big"}`, json(400, `{"error":{"code":"x.bad","message":"no"}}`)); len(got) != 0 {
		t.Fatalf("a refusal: %v", got)
	}
}
