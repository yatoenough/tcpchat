package user

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"strings"
	"sync"
)

const MaxUsernameLength = 32

var (
	ErrUsernameRegistered = errors.New("username already registered")
	ErrInvalidUsername    = errors.New("username must be 1-32 characters: letters, digits, '_' or '-'")
)

type account struct {
	name    string // username as originally registered
	keyHash [sha256.Size]byte
}

// Store keeps registered accounts in memory. Usernames are matched
// case-insensitively and only a hash of each access key is kept.
type Store struct {
	mu       sync.RWMutex
	accounts map[string]account // keyed by normalized username
}

func NewStore() *Store {
	return &Store{
		accounts: make(map[string]account),
	}
}

// ValidateUsername reports whether name is an acceptable username.
func ValidateUsername(name string) error {
	if name == "" || len(name) > MaxUsernameLength {
		return ErrInvalidUsername
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return ErrInvalidUsername
		}
	}
	return nil
}

// Normalize returns the canonical form used to compare usernames.
func Normalize(name string) string {
	return strings.ToLower(name)
}

// RegisterUser creates an account and returns its newly generated access key.
func (s *Store) RegisterUser(username string) (string, error) {
	if err := ValidateUsername(username); err != nil {
		return "", err
	}

	key := rand.Text()

	s.mu.Lock()
	defer s.mu.Unlock()

	id := Normalize(username)
	if _, exists := s.accounts[id]; exists {
		return "", ErrUsernameRegistered
	}
	s.accounts[id] = account{name: username, keyHash: sha256.Sum256([]byte(key))}

	return key, nil
}

func (s *Store) UserRegistered(username string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	_, ok := s.accounts[Normalize(username)]
	return ok
}

// CanLogin checks the key for username. On success it returns the username
// as it was registered.
func (s *Store) CanLogin(username, key string) (string, bool) {
	s.mu.RLock()
	acc, exists := s.accounts[Normalize(username)]
	s.mu.RUnlock()

	keyHash := sha256.Sum256([]byte(key))
	if !exists || subtle.ConstantTimeCompare(acc.keyHash[:], keyHash[:]) != 1 {
		return "", false
	}
	return acc.name, true
}
