package server

// The API's shapes checked against real traffic (pre-v1 F-15, D-22). With
// NOS_API_CHECK=1, which only the tests and the live passes set, nosd checks
// each request an operation accepted and each response it sent against the
// operation's schemas, and reports every mismatch: a type in the table that
// isn't what the handler reads or writes fails a test instead of a page.

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"reflect"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
	"github.com/xeipuuv/gojsonschema"
)

const (
	apiCheckEnv = "NOS_API_CHECK"
	// apiCheckMaxBody is the most of a body the check reads; a larger one
	// is reported, not checked.
	apiCheckMaxBody = 8 << 20
)

func apiCheckEnabled() bool { return os.Getenv(apiCheckEnv) == "1" }

// apiMismatches collects what the check found, for the tests (TestMain).
var (
	apiMismatchMu sync.Mutex
	apiMismatches []string
)

func takeAPIMismatches() []string {
	apiMismatchMu.Lock()
	defer apiMismatchMu.Unlock()
	out := apiMismatches
	apiMismatches = nil
	return out
}

type apiChecker struct {
	mux    chi.Routes
	logger *zerolog.Logger
	gen    apiSchemas
	// schemas holds each operation's request ("in"), response ("out") and
	// the error schema, made once all types are reflected.
	schemas  map[string]map[string]any
	mu       sync.Mutex
	compiled map[string]*gojsonschema.Schema
	defs     map[string]map[string]any
}

func newAPIChecker(mux chi.Routes, logger *zerolog.Logger) *apiChecker {
	c := &apiChecker{mux: mux, logger: logger, gen: newAPISchemas(), schemas: map[string]map[string]any{}, compiled: map[string]*gojsonschema.Schema{}}
	for k, op := range apiTypes {
		if isJSONBody(op.In) {
			c.schemas[k+" in"] = c.gen.in.schemaOf(reflect.TypeOf(op.In))
		}
		if isJSONBody(op.Out) {
			c.schemas[k+" out"] = c.gen.out.schemaOf(reflect.TypeOf(op.Out))
		}
	}
	c.schemas["error"] = c.gen.out.schemaOf(reflect.TypeOf(ErrorResponse{}))
	c.defs = c.gen.defs()
	return c
}

func isJSONBody(v any) bool {
	if v == nil {
		return false
	}
	_, nj := v.(notJSON)
	return !nj
}

func (c *apiChecker) schema(key string) (*gojsonschema.Schema, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.compiled[key]; ok {
		return s, nil
	}
	root := map[string]any{"components": map[string]any{"schemas": c.defs}}
	for k, v := range c.schemas[key] {
		root[k] = v
	}
	s, err := gojsonschema.NewSchema(gojsonschema.NewGoLoader(root))
	if err != nil {
		return nil, err
	}
	c.compiled[key] = s
	return s, nil
}

func (c *apiChecker) validate(key string, body []byte) error {
	s, err := c.schema(key)
	if err != nil {
		return fmt.Errorf("the schema: %w", err)
	}
	res, err := s.Validate(gojsonschema.NewBytesLoader(body))
	if err != nil {
		return fmt.Errorf("not JSON: %w", err)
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

func (c *apiChecker) report(op, what string) {
	msg := op + ": " + what
	apiMismatchMu.Lock()
	apiMismatches = append(apiMismatches, msg)
	apiMismatchMu.Unlock()
	if c.logger != nil {
		c.logger.Error().Str("event", "api.shape_mismatch").Str("operation", op).Msg(what)
	}
}

// operation finds the table entry of the route r goes to.
func (c *apiChecker) operation(r *http.Request) (string, opTypes, bool) {
	rctx := chi.NewRouteContext()
	if !c.mux.Match(rctx, r.Method, r.URL.Path) {
		return "", opTypes{}, false
	}
	p := chiParam.ReplaceAllString(rctx.RoutePattern(), "{$1}")
	if len(p) > 1 {
		p = strings.TrimSuffix(p, "/")
	}
	k := opKey(r.Method, p)
	op, ok := apiTypes[k]
	return k, op, ok
}

func (c *apiChecker) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, op, ok := c.operation(r)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		var reqBody []byte
		if isJSONBody(op.In) && r.Body != nil {
			reqBody, _ = io.ReadAll(io.LimitReader(r.Body, apiCheckMaxBody))
			r.Body = struct {
				io.Reader
				io.Closer
			}{io.MultiReader(bytes.NewReader(reqBody), r.Body), r.Body}
		}
		rec := &recordingWriter{ResponseWriter: w, status: http.StatusOK, keep: isJSONBody(op.Out) || op.Out == nil}
		next.ServeHTTP(rec, r)
		c.check(key, op, reqBody, rec)
	})
}

func (c *apiChecker) check(key string, op opTypes, reqBody []byte, rec *recordingWriter) {
	if rec.status >= 400 {
		if isJSONType(rec.Header().Get("Content-Type")) && !rec.over {
			if err := c.validate("error", rec.body.Bytes()); err != nil {
				c.report(key, fmt.Sprintf("the %d error body: %v", rec.status, err))
			}
		}
		return
	}
	if rec.status != op.status() {
		c.report(key, fmt.Sprintf("answered %d, the table says %d", rec.status, op.status()))
	}
	if len(bytes.TrimSpace(reqBody)) > 0 {
		if err := c.validate(key+" in", reqBody); err != nil {
			c.report(key, "the request: "+err.Error())
		}
	}
	switch {
	case rec.over:
		c.report(key, "a response too large to check")
	case op.Out == nil:
		if len(bytes.TrimSpace(rec.body.Bytes())) > 0 && rec.status != http.StatusNotModified {
			c.report(key, "a body where the table says none")
		}
	case isJSONBody(op.Out):
		if err := c.validate(key+" out", rec.body.Bytes()); err != nil {
			c.report(key, "the response: "+err.Error())
		}
	}
}

func isJSONType(ct string) bool {
	mt, _, err := mime.ParseMediaType(ct)
	return err == nil && (mt == "application/json" || strings.HasSuffix(mt, "+json"))
}

// recordingWriter passes a response through and keeps a copy of its body
// (keep); streams and files pass through untouched.
type recordingWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	keep        bool
	over        bool
	body        bytes.Buffer
}

func (w *recordingWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status, w.wroteHeader = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *recordingWriter) Write(b []byte) (int, error) {
	w.wroteHeader = true
	if w.keep && !w.over {
		if w.body.Len()+len(b) > apiCheckMaxBody {
			w.over = true
		} else {
			w.body.Write(b)
		}
	}
	return w.ResponseWriter.Write(b)
}

func (w *recordingWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *recordingWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("the response writer can't be hijacked")
	}
	return h.Hijack()
}

func (w *recordingWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
