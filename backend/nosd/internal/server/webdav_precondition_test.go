package server

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/net/webdav"
)

// A sync client sends the ETag it last saw with a change; another device's
// write since makes it refuse with 412, not lose that write (pre-v1 #70:
// uploads and deletes were unconditional; x/net/webdav ignores If-Match).
func TestWebDAVPreconditions(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(file)
	etag := davETag(fi)
	missing := filepath.Join(dir, "new.txt")
	sumV1 := fmt.Sprintf("%x", sha256.Sum256([]byte("v1")))
	sumOther := fmt.Sprintf("%x", sha256.Sum256([]byte("v2")))
	for _, c := range []struct {
		name   string
		header string
		value  string
		path   string
		want   int
	}{
		{"no precondition", "", "", file, 0},
		{"the ETag it saw", "If-Match", etag, file, 0},
		{"one of several", "If-Match", `"other", ` + etag, file, 0},
		{"changed since", "If-Match", `"0123"`, file, http.StatusPreconditionFailed},
		{"deleted since", "If-Match", etag, missing, http.StatusPreconditionFailed},
		{"any version, there", "If-Match", "*", file, 0},
		{"any version, gone", "If-Match", "*", missing, http.StatusPreconditionFailed},
		{"new, and it is", "If-None-Match", "*", missing, 0},
		{"new, but made since", "If-None-Match", "*", file, http.StatusPreconditionFailed},
		// The sync clients send the SHA-256 of the version they last synced.
		{"the content it synced", "X-Nos-If-Hash", sumV1, file, 0},
		{"content changed since", "X-Nos-If-Hash", sumOther, file, http.StatusPreconditionFailed},
		{"content deleted since", "X-Nos-If-Hash", sumV1, missing, http.StatusPreconditionFailed},
	} {
		r := httptest.NewRequest(http.MethodPut, "/dav/s/a.txt", nil)
		if c.header != "" {
			r.Header.Set(c.header, c.value)
		}
		if got := davPrecondition(r, c.path, sha256File); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

// The ETag the check uses is the one the WebDAV handler gives clients.
func TestWebDAVETagMatchesTheHandlers(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &webdav.Handler{Prefix: "/dav/s", FileSystem: &shareFileSystem{basePath: dir}, LockSystem: webdav.NewMemLS()}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodHead, "/dav/s/a.txt", nil))
	fi, _ := os.Stat(filepath.Join(dir, "a.txt"))
	if got := rr.Header().Get("ETag"); got == "" || got != davETag(fi) {
		t.Fatalf("handler ETag %q, check's %q", got, davETag(fi))
	}
}

// sha256File hashes a file, as the change tracker does.
func sha256File(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(b)), nil
}
