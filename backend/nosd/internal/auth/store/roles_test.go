package store

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
)

func twoAdmins(t *testing.T) (*Store, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "users.json")
	s, _ := New(p)
	for _, u := range []User{
		{ID: "a1", Username: "admin1", PasswordHash: "x", Roles: []string{"admin"}},
		{ID: "a2", Username: "admin2", PasswordHash: "x", Roles: []string{"admin"}},
	} {
		if err := s.UpsertUser(u); err != nil {
			t.Fatal(err)
		}
	}
	return s, p
}

// The last administrator keeps the role: the check and the change are one
// update under the store's lock (pre-v1 #42: the handler counted admins,
// then saved).
func TestSetRolesKeepsTheLastAdmin(t *testing.T) {
	s, _ := twoAdmins(t)
	u, err := s.SetRoles("a1", []string{"user"})
	if err != nil || u.Roles[0] != "user" {
		t.Fatalf("one of two admins: %v %v", u.Roles, err)
	}
	if _, err := s.SetRoles("a2", []string{"user"}); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("the last admin: %v", err)
	}
	if _, err := s.SetRoles("nope", []string{"user"}); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("missing user: %v", err)
	}
}

// Two admins demoting each other at once leave one admin, every time.
func TestSetRolesConcurrentDemotionsLeaveAnAdmin(t *testing.T) {
	for round := 0; round < 25; round++ {
		s, _ := twoAdmins(t)
		var wg sync.WaitGroup
		for _, id := range []string{"a1", "a2"} {
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				_, _ = s.SetRoles(id, []string{"user"})
			}(id)
		}
		wg.Wait()
		if !s.HasAdmin() {
			t.Fatalf("round %d: no administrator left", round)
		}
	}
}

// Only the roles change: a change made to the user meanwhile is kept (the
// handler saved the whole user it had read).
func TestSetRolesChangesOnlyTheRoles(t *testing.T) {
	s, _ := twoAdmins(t)
	u, _ := s.FindByID("a1")
	u.PasswordHash = "changed"
	if err := s.UpsertUser(u); err != nil {
		t.Fatal(err)
	}
	got, err := s.SetRoles("a1", []string{"user"})
	if err != nil || got.PasswordHash != "changed" {
		t.Fatalf("roles change lost the password change: %q %v", got.PasswordHash, err)
	}
}
