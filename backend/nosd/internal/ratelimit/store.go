package ratelimit

import (
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"nos/backend/nosd/internal/fsatomic"
)

// State represents a simple rate-limit state persisted to disk
type State struct {
	Version int               `json:"version"`
	Buckets map[string]Bucket `json:"buckets"`
}

type Bucket struct {
	Hits   int    `json:"hits"`
	Window string `json:"window"`
}

type Store struct {
	path        string
	mu          sync.RWMutex
	st          State
	lastPersist time.Time
	ops         int
}

var (
	openMu sync.Mutex
	opened = map[string]*Store{}
)

// Open returns the process's one store for path: the router counts with it
// and main flushes it at shutdown (pre-v1 #32: they had a store each on the
// same file, and main's, loaded at startup, was saved over the live counts).
func Open(path string) *Store {
	openMu.Lock()
	defer openMu.Unlock()
	if s, ok := opened[path]; ok {
		return s
	}
	s := New(path)
	opened[path] = s
	return s
}

// New loads a store of its own from path (tests; nosd uses Open).
func New(path string) *Store {
	s := &Store{path: path, st: State{Version: 1, Buckets: map[string]Bucket{}}}
	_ = s.load()
	return s
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var st State
	ok, err := fsatomic.LoadJSON(s.path, &st)
	if err != nil || !ok {
		return err
	}
	s.st = st
	if s.st.Buckets == nil {
		s.st.Buckets = map[string]Bucket{}
	}
	s.lastPersist = time.Now()
	return nil
}

func (s *Store) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.st
}

func (s *Store) Put(key string, b Bucket) error {
	s.mu.Lock()
	s.st.Buckets[key] = b
	st := s.st
	s.mu.Unlock()
	_ = os.MkdirAll(filepath.Dir(s.path), 0o755)
	return fsatomic.WithLock(s.path, func() error {
		return fsatomic.SaveJSON(s.path, st, fs.FileMode(0o600))
	})
}

// Allow applies a fixed-window limit (max within window) and persists the bucket when needed.
// Returns ok, remaining, and resetAt time.
func (s *Store) Allow(key string, limit int, window time.Duration) (bool, int, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, resetAt := s.currentLocked(key, window)
	if b.Hits >= limit {
		s.maybePersistLocked()
		return false, 0, resetAt
	}
	b.Hits++
	s.st.Buckets[key] = b
	s.maybePersistLocked()
	return true, max(limit-b.Hits, 0), resetAt
}

// Blocked reports whether key has used up limit within its window, without
// counting this call, and when the window ends.
func (s *Store) Blocked(key string, limit int, window time.Duration) (bool, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, resetAt := s.currentLocked(key, window)
	return b.Hits >= limit, resetAt
}

// Fail counts one failure for key in its window.
func (s *Store) Fail(key string, window time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, _ := s.currentLocked(key, window)
	b.Hits++
	s.st.Buckets[key] = b
	s.maybePersistLocked()
}

// Clear forgets key's count.
func (s *Store) Clear(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.st.Buckets[key]; ok {
		delete(s.st.Buckets, key)
		s.maybePersistLocked()
	}
}

// currentLocked returns key's bucket, started afresh when its window has
// passed, and when the window ends.
func (s *Store) currentLocked(key string, window time.Duration) (Bucket, time.Time) {
	now := time.Now().UTC()
	b := s.st.Buckets[key]
	start := parseWindow(b.Window)
	if start.IsZero() || now.Sub(start) >= window {
		start = now
		b = Bucket{Window: start.Format(time.RFC3339Nano)}
	}
	return b, start.Add(window)
}

// Flush forces a persist to disk.
func (s *Store) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.persistLocked()
}

func (s *Store) persistLocked() error {
	st := s.st
	_ = os.MkdirAll(filepath.Dir(s.path), 0o755)
	if err := fsatomic.WithLock(s.path, func() error {
		return fsatomic.SaveJSON(s.path, st, fs.FileMode(0o600))
	}); err != nil {
		return err
	}
	s.lastPersist = time.Now()
	s.ops = 0
	return nil
}

// maybePersistLocked persists every ~2s or every 10 ops to reduce IO.
func (s *Store) maybePersistLocked() {
	s.ops++
	if s.ops%10 == 0 || time.Since(s.lastPersist) >= 2*time.Second {
		_ = s.persistLocked()
	}
}

func parseWindow(val string) time.Time {
	if val == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, val); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, val); err == nil {
		return t
	}
	return time.Time{}
}

func NowUTC() string { return time.Now().UTC().Format(time.RFC3339) }
