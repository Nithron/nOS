package server

// Conditional writes for sync clients (pre-v1 #70). x/net/webdav ignores
// If-Match and If-None-Match, so an upload or a delete went through even
// when another device had changed the file since the client last saw it,
// and that change was lost. Here a PUT or DELETE with a precondition is
// checked against the file first: If-Match with the ETag the client saw
// (or "*": it must exist), If-None-Match "*" for a file the client creates,
// and X-Nos-If-Hash with the SHA-256 of the version the sync client last
// synced (it keeps that, not an ETag). A mismatch is 412; the client keeps
// its version as a conflict copy.

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
)

// davETag is the ETag x/net/webdav gives a file (its findETag): the
// modification time in nanoseconds and the size, in hex, quoted.
func davETag(fi os.FileInfo) string {
	return fmt.Sprintf(`"%x%x"`, fi.ModTime().UnixNano(), fi.Size())
}

// davHasPrecondition reports whether a request carries one.
func davHasPrecondition(r *http.Request) bool {
	return r.Header.Get("If-Match") != "" || r.Header.Get("If-None-Match") != "" || r.Header.Get("X-Nos-If-Hash") != ""
}

// davPrecondition checks a request's If-Match, If-None-Match and
// X-Nos-If-Hash against the file at path (hashOf gives its SHA-256): 0 when
// they hold (or there are none), else 412.
func davPrecondition(r *http.Request, path string, hashOf func(string) (string, error)) int {
	if !davHasPrecondition(r) {
		return 0
	}
	ifMatch, ifNoneMatch, ifHash := r.Header.Get("If-Match"), r.Header.Get("If-None-Match"), r.Header.Get("X-Nos-If-Hash")
	fi, err := os.Stat(path)
	exists := err == nil
	if ifHash != "" {
		if !exists || hashOf == nil {
			return http.StatusPreconditionFailed
		}
		if sum, err := hashOf(path); err != nil || !strings.EqualFold(sum, strings.TrimSpace(ifHash)) {
			return http.StatusPreconditionFailed
		}
	}
	if ifMatch != "" {
		if !exists || !etagListHas(ifMatch, davETag(fi)) {
			return http.StatusPreconditionFailed
		}
	}
	if strings.TrimSpace(ifNoneMatch) == "*" && exists {
		return http.StatusPreconditionFailed
	}
	return 0
}

// etagListHas reports whether a header's list of ETags names etag, or is "*".
func etagListHas(list, etag string) bool {
	for _, e := range strings.Split(list, ",") {
		e = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(e), "W/"))
		if e == "*" || e == etag {
			return true
		}
	}
	return false
}

// pathLocks serializes nosd's own conditional writes to one path, so the
// check and the write aren't split by another of them.
type pathLocks struct {
	mu sync.Mutex
	m  map[string]*pathLock
}

type pathLock struct {
	sync.Mutex
	users int
}

// lock takes path's lock and returns its release.
func (p *pathLocks) lock(path string) func() {
	p.mu.Lock()
	if p.m == nil {
		p.m = map[string]*pathLock{}
	}
	l := p.m[path]
	if l == nil {
		l = &pathLock{}
		p.m[path] = l
	}
	l.users++
	p.mu.Unlock()
	l.Lock()
	return func() {
		l.Unlock()
		p.mu.Lock()
		if l.users--; l.users == 0 {
			delete(p.m, path)
		}
		p.mu.Unlock()
	}
}
