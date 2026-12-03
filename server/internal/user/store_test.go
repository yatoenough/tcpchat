package user

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateUsername(t *testing.T) {
	valid := []string{"a", "Alice", "bob_42", "x-y", strings.Repeat("z", MaxUsernameLength)}
	invalid := []string{"", "with space", "émile", "a\x1b[2J", "semi;colon", strings.Repeat("z", MaxUsernameLength+1)}

	for _, name := range valid {
		if err := ValidateUsername(name); err != nil {
			t.Errorf("ValidateUsername(%q) = %v, want nil", name, err)
		}
	}
	for _, name := range invalid {
		if err := ValidateUsername(name); !errors.Is(err, ErrInvalidUsername) {
			t.Errorf("ValidateUsername(%q) = %v, want ErrInvalidUsername", name, err)
		}
	}
}

func TestRegisterAndLogin(t *testing.T) {
	s := NewStore()

	key, err := s.RegisterUser("Alice")
	if err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}
	if len(key) < 20 {
		t.Errorf("key %q is too short", key)
	}

	if _, err := s.RegisterUser("alice"); !errors.Is(err, ErrUsernameRegistered) {
		t.Errorf("registering a name differing only in case: err = %v, want ErrUsernameRegistered", err)
	}
	if !s.UserRegistered("ALICE") {
		t.Error("UserRegistered should match case-insensitively")
	}

	name, ok := s.CanLogin("aLiCe", key)
	if !ok || name != "Alice" {
		t.Errorf("CanLogin with correct key = (%q, %v), want (\"Alice\", true)", name, ok)
	}
	if _, ok := s.CanLogin("Alice", key+"x"); ok {
		t.Error("CanLogin accepted a wrong key")
	}
	if _, ok := s.CanLogin("nobody", key); ok {
		t.Error("CanLogin accepted an unknown user")
	}
}

func TestKeysAreUniqueAndNotStoredInPlainText(t *testing.T) {
	s := NewStore()
	k1, _ := s.RegisterUser("one")
	k2, _ := s.RegisterUser("two")
	if k1 == k2 {
		t.Fatal("two registrations produced the same key")
	}
	for _, acc := range s.accounts {
		if strings.Contains(string(acc.keyHash[:]), k1) || strings.Contains(string(acc.keyHash[:]), k2) {
			t.Fatal("store holds a key in plain text")
		}
	}
}
