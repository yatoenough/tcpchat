package user

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"sync"
)

const keyLength = 20

var ErrUsernameRegistered = errors.New("username already registered")

type Store struct {
	keyMap map[string]string
	mu     sync.RWMutex
}

func NewStore() *Store {
	return &Store{
		keyMap: make(map[string]string),
	}
}

func (s *Store) RegisterUser(username string) (string, error) {
	charset := "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

	b := make([]byte, keyLength)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	for i, v := range b {
		b[i] = charset[v%byte(len(charset))]
	}

	key := string(b)

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.keyMap[username]; exists {
		return "", ErrUsernameRegistered
	}
	s.keyMap[username] = key

	return key, nil
}

func (s *Store) UserRegistered(username string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	_, ok := s.keyMap[username]
	return ok
}

func (s *Store) CanLogin(username, key string) bool {
	s.mu.RLock()
	storedKey, exists := s.keyMap[username]
	s.mu.RUnlock()

	return exists && subtle.ConstantTimeCompare([]byte(storedKey), []byte(key)) == 1
}
