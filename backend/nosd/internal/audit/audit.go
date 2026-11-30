// Package audit keeps nOS's audit log (decision D-10 of
// docs/dev/pre-v1-plan.md): JSON lines, each carrying the SHA-256 of the
// entry before it, so an edit or a deletion breaks the chain where it
// happened. Rotated at a size; whole files older than the retention go.
package audit

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	current = "audit.jsonl"
	// MaxFileBytes is when the current file is rotated.
	MaxFileBytes = 8 << 20
	// DefaultRetentionDays is how long rotated files are kept.
	DefaultRetentionDays = 365
	genesis              = "0000000000000000000000000000000000000000000000000000000000000000"
	// maxDetail caps an entry's detail (a line stays short).
	maxDetail = 2048
)

// Actor is who did something.
type Actor struct {
	UID      string `json:"uid,omitempty"`
	Username string `json:"username,omitempty"`
	// Via: "session", "token:<id>", "setup", "recovery" or "anonymous".
	Via string `json:"via"`
	IP  string `json:"ip,omitempty"`
}

// Entry is one line of the log.
type Entry struct {
	Seq    int64             `json:"seq"`
	Time   time.Time         `json:"time"`
	Actor  Actor             `json:"actor"`
	Action string            `json:"action"`
	Target map[string]string `json:"target,omitempty"`
	Status int               `json:"status"`
	// Outcome: "ok" or "failed".
	Outcome   string `json:"outcome"`
	Detail    string `json:"detail,omitempty"`
	RequestID string `json:"request_id,omitempty"`
	Prev      string `json:"prev"`
	Hash      string `json:"hash"`
}

// Log is the audit log in dir.
type Log struct {
	dir       string
	mu        sync.Mutex
	now       func() time.Time
	retention int
	seq       int64
	last      string
	ready     bool
}

func New(dir string) *Log {
	return &Log{dir: dir, now: time.Now, retention: DefaultRetentionDays}
}

func hashOf(e Entry) string {
	e.Hash = ""
	b, _ := json.Marshal(e)
	sum := sha256.Sum256(append([]byte(e.Prev+"\n"), b...))
	return hex.EncodeToString(sum[:])
}

// files returns the log's files, oldest first (rotated ones are named by
// the time they were closed, so they sort).
func (l *Log) files() ([]string, error) {
	rotated, err := filepath.Glob(filepath.Join(l.dir, "audit-*.jsonl"))
	if err != nil {
		return nil, err
	}
	sort.Strings(rotated)
	cur := filepath.Join(l.dir, current)
	if _, err := os.Stat(cur); err == nil {
		rotated = append(rotated, cur)
	}
	return rotated, nil
}

// load finds the last entry, to continue the chain (callers hold mu).
func (l *Log) load() error {
	if l.ready {
		return nil
	}
	l.last, l.seq = genesis, 0
	files, err := l.files()
	if err != nil {
		return err
	}
	for i := len(files) - 1; i >= 0; i-- {
		var last *Entry
		if err := eachLine(files[i], func(e Entry) bool { e2 := e; last = &e2; return true }); err != nil {
			return err
		}
		if last != nil {
			l.last, l.seq = last.Hash, last.Seq
			break
		}
	}
	l.ready = true
	// At startup too: a log that no longer fills up still loses old files.
	return l.prune()
}

func eachLine(path string, fn func(Entry) bool) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var e Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return fmt.Errorf("%s: a line that isn't an entry: %w", filepath.Base(path), err)
		}
		if !fn(e) {
			return nil
		}
	}
	return sc.Err()
}

// Write appends an entry, chained to the one before.
func (l *Log) Write(e Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(l.dir, 0o700); err != nil {
		return err
	}
	if err := l.load(); err != nil {
		return err
	}
	if err := l.rotateIfFull(); err != nil {
		return err
	}
	if len(e.Detail) > maxDetail {
		e.Detail = e.Detail[:maxDetail] + "…"
	}
	l.seq++
	e.Seq = l.seq
	if e.Time.IsZero() {
		e.Time = l.now().UTC()
	}
	if e.Outcome == "" {
		e.Outcome = "ok"
		if e.Status >= 400 {
			e.Outcome = "failed"
		}
	}
	e.Prev = l.last
	e.Hash = hashOf(e)
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(l.dir, current), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		return err
	}
	l.last = e.Hash
	return nil
}

func (l *Log) rotateIfFull() error {
	cur := filepath.Join(l.dir, current)
	fi, err := os.Stat(cur)
	if err != nil || fi.Size() < MaxFileBytes {
		return nil
	}
	// The time it was closed, then the last sequence number: they sort, and
	// two rotations in the same instant don't collide.
	name := fmt.Sprintf("audit-%s-%012d.jsonl", l.now().UTC().Format("20060102T150405Z"), l.seq)
	if err := os.Rename(cur, filepath.Join(l.dir, name)); err != nil {
		return err
	}
	return l.prune()
}

// prune removes rotated files whose last entry is older than the retention.
func (l *Log) prune() error {
	if l.retention <= 0 {
		return nil
	}
	cutoff := l.now().Add(-time.Duration(l.retention) * 24 * time.Hour)
	files, err := l.files()
	if err != nil {
		return err
	}
	for _, f := range files {
		if filepath.Base(f) == current {
			continue
		}
		var newest time.Time
		_ = eachLine(f, func(e Entry) bool { newest = e.Time; return true })
		if !newest.IsZero() && newest.Before(cutoff) {
			_ = os.Remove(f)
		}
	}
	return nil
}

// SetRetention sets how many days rotated files are kept (at least 30).
func (l *Log) SetRetention(days int) error {
	if days < 30 || days > 3650 {
		return errors.New("retention: 30 to 3650 days")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.retention = days
	return l.prune()
}

func (l *Log) Retention() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.retention
}

// Query selects entries, newest first.
type Query struct {
	// Text matches the action, the actor's name, the target or the detail.
	Text string
	// Before: only entries with a lower sequence number (paging); 0 = all.
	Before int64
	Limit  int
	Since  time.Time
}

func (q Query) matches(e Entry) bool {
	if q.Before > 0 && e.Seq >= q.Before {
		return false
	}
	if !q.Since.IsZero() && e.Time.Before(q.Since) {
		return false
	}
	if q.Text == "" {
		return true
	}
	t := strings.ToLower(q.Text)
	hay := []string{e.Action, e.Actor.Username, e.Actor.Via, e.Actor.IP, e.Detail}
	for k, v := range e.Target {
		hay = append(hay, k+"="+v)
	}
	for _, h := range hay {
		if strings.Contains(strings.ToLower(h), t) {
			return true
		}
	}
	return false
}

// Find returns the entries matching q, newest first.
func (l *Log) Find(q Query) ([]Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	files, err := l.files()
	if err != nil {
		return nil, err
	}
	var all []Entry
	for _, f := range files {
		if err := eachLine(f, func(e Entry) bool {
			if q.matches(e) {
				all = append(all, e)
			}
			return true
		}); err != nil {
			return nil, err
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Seq > all[j].Seq })
	if q.Limit > 0 && len(all) > q.Limit {
		all = all[:q.Limit]
	}
	return all, nil
}

// Broken is where the chain doesn't hold.
type Broken struct {
	Seq    int64  `json:"seq"`
	File   string `json:"file"`
	Reason string `json:"reason"`
}

// Verify walks the chain; nil when every entry holds. The oldest kept
// entry's predecessor may have been pruned, so the chain starts there.
func (l *Log) Verify() (*Broken, int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	files, err := l.files()
	if err != nil {
		return nil, 0, err
	}
	var prev string
	var seq int64
	n := 0
	var broken *Broken
	for _, f := range files {
		err := eachLine(f, func(e Entry) bool {
			n++
			switch {
			case hashOf(e) != e.Hash:
				broken = &Broken{e.Seq, filepath.Base(f), "the entry was changed"}
			case n > 1 && e.Prev != prev:
				broken = &Broken{e.Seq, filepath.Base(f), "an entry before it is missing or was changed"}
			case n > 1 && e.Seq != seq+1:
				broken = &Broken{e.Seq, filepath.Base(f), "entries are missing before it"}
			}
			prev, seq = e.Hash, e.Seq
			return broken == nil
		})
		if err != nil {
			return &Broken{0, filepath.Base(f), err.Error()}, n, nil
		}
		if broken != nil {
			return broken, n, nil
		}
	}
	return nil, n, nil
}
