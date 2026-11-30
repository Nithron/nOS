// Package apitokens keeps the API tokens services (nAI, scripts, nosctl)
// use instead of a browser session (decision D-8 of docs/dev/pre-v1-plan.md).
// A token is shown once; only its SHA-256 is stored.
package apitokens

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"nos/backend/nosd/internal/fsatomic"
)

// Prefix starts every token, so a leaked one is easy to recognise.
const Prefix = "nos_at_"

// lastUsedEvery is how often a token's last use is written back (not on
// every request).
const lastUsedEvery = time.Minute

// Areas are what a scope names; each has :read (GET) and :write (changes).
var Areas = []string{"shares", "pools", "snapshots", "backups", "apps", "system"}

var (
	ErrNotFound = errors.New("token not found")
	ErrInvalid  = errors.New("invalid token")
	reName      = regexp.MustCompile(`^[\p{L}\p{N} ._-]{1,64}$`)
	reExpiry    = regexp.MustCompile(`^([1-9][0-9]{0,3})([dwmy])$`)
)

// Token is a stored token, without its secret.
type Token struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Type       string     `json:"type"`
	Scopes     []string   `json:"scopes"`
	OwnerUID   string     `json:"owner_uid"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	LastUsedIP string     `json:"last_used_ip,omitempty"`
	Hash       string     `json:"hash,omitempty"`
}

// Public is a token as the API shows it (no hash).
func (t Token) Public() Token {
	t.Hash = ""
	return t
}

// Has reports whether the token carries scope.
func (t Token) Has(scope string) bool {
	for _, s := range t.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// Store is the token file (/etc/nos/api-tokens.json, 0600).
type Store struct {
	path string
	mu   sync.Mutex
	now  func() time.Time
}

func New(path string) *Store { return &Store{path: path, now: time.Now} }

type file struct {
	Tokens []Token `json:"tokens"`
}

func (s *Store) load() ([]Token, error) {
	var f file
	if _, err := fsatomic.LoadJSON(s.path, &f); err != nil {
		return nil, fmt.Errorf("read tokens: %w", err)
	}
	return f.Tokens, nil
}

func (s *Store) save(ts []Token) error {
	if ts == nil {
		ts = []Token{}
	}
	return fsatomic.SaveJSON(s.path, file{Tokens: ts}, 0o600)
}

// ValidScopes checks a requested scope list and returns it sorted and
// without repeats; it may not be empty.
func ValidScopes(scopes []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, area := range Areas {
		for _, kind := range []string{"read", "write"} {
			sc := area + ":" + kind
			for _, want := range scopes {
				if want == sc && !seen[sc] {
					seen[sc] = true
					out = append(out, sc)
				}
			}
		}
	}
	for _, want := range scopes {
		if !seen[want] {
			return nil, fmt.Errorf("unknown scope %q", want)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("a token needs at least one scope")
	}
	return out, nil
}

// ParseExpiry reads "30d", "12w", "6m" or "1y"; "" means no expiry.
func ParseExpiry(v string, from time.Time) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	m := reExpiry.FindStringSubmatch(v)
	if m == nil {
		return nil, fmt.Errorf("expiry %q: use a number and d, w, m or y (30d, 1y)", v)
	}
	n, _ := strconv.Atoi(m[1])
	var t time.Time
	switch m[2] {
	case "d":
		t = from.AddDate(0, 0, n)
	case "w":
		t = from.AddDate(0, 0, 7*n)
	case "m":
		t = from.AddDate(0, n, 0)
	default:
		t = from.AddDate(n, 0, 0)
	}
	if t.Sub(from) > 5*365*24*time.Hour {
		return nil, errors.New("expiry: at most 5 years")
	}
	return &t, nil
}

func hashOf(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Create makes a token for ownerUID and returns it with its secret value,
// which is never stored or shown again.
func (s *Store) Create(name string, scopes []string, expiry, ownerUID string) (Token, string, error) {
	name = strings.TrimSpace(name)
	if !reName.MatchString(name) {
		return Token{}, "", errors.New("name: 1 to 64 letters, digits, spaces, dots, dashes or underscores")
	}
	sc, err := ValidScopes(scopes)
	if err != nil {
		return Token{}, "", err
	}
	now := s.now().UTC()
	exp, err := ParseExpiry(expiry, now)
	if err != nil {
		return Token{}, "", err
	}
	secret, err := randomString(32)
	if err != nil {
		return Token{}, "", err
	}
	id, err := randomString(9)
	if err != nil {
		return Token{}, "", err
	}
	value := Prefix + secret
	t := Token{ID: id, Name: name, Type: "service", Scopes: sc, OwnerUID: ownerUID, CreatedAt: now, ExpiresAt: exp, Hash: hashOf(value)}
	s.mu.Lock()
	defer s.mu.Unlock()
	err = fsatomic.WithLock(s.path, func() error {
		ts, err := s.load()
		if err != nil {
			return err
		}
		return s.save(append(ts, t))
	})
	if err != nil {
		return Token{}, "", err
	}
	return t, value, nil
}

// List returns every token (with hashes; callers show Public()).
func (s *Store) List() ([]Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

// Revoke deletes a token.
func (s *Store) Revoke(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fsatomic.WithLock(s.path, func() error {
		ts, err := s.load()
		if err != nil {
			return err
		}
		out := make([]Token, 0, len(ts))
		for _, t := range ts {
			if t.ID != id {
				out = append(out, t)
			}
		}
		if len(out) == len(ts) {
			return ErrNotFound
		}
		return s.save(out)
	})
}

// Verify finds the live token with this value and notes its use from ip.
func (s *Store) Verify(value, ip string) (Token, error) {
	if !strings.HasPrefix(value, Prefix) {
		return Token{}, ErrInvalid
	}
	h := hashOf(value)
	s.mu.Lock()
	defer s.mu.Unlock()
	ts, err := s.load()
	if err != nil {
		return Token{}, err
	}
	now := s.now().UTC()
	for i, t := range ts {
		if subtle.ConstantTimeCompare([]byte(t.Hash), []byte(h)) != 1 {
			continue
		}
		if t.ExpiresAt != nil && !now.Before(*t.ExpiresAt) {
			return Token{}, ErrInvalid
		}
		if t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) >= lastUsedEvery || t.LastUsedIP != ip {
			ts[i].LastUsedAt, ts[i].LastUsedIP = &now, ip
			_ = fsatomic.WithLock(s.path, func() error { return s.save(ts) })
			t = ts[i]
		}
		return t, nil
	}
	return Token{}, ErrInvalid
}
