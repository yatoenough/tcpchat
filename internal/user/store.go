package user

import (
	"crypto/rand"
	"sync"
)

type UserStore struct {
	keyMap map[string]string
	mu     sync.Mutex
}

func NewStore() *UserStore {
	return &UserStore{
		keyMap: make(map[string]string),
	}
}

func (s *UserStore) RegisterUser(username string) (string, error) {
	charset := "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	for i, v := range b {
		b[i] = charset[v%byte(len(charset))]
	}

	key := string(b)

	s.mu.Lock()
	s.keyMap[username] = key
	s.mu.Unlock()

	return key, nil
}

func (s *UserStore) UserRegistered(username string) bool {
	_, ok := s.keyMap[username]
	return ok
}

func (s *UserStore) CanLogin(username, key string) bool {
	if storedKey := s.keyMap[username]; storedKey == key {
		return true
	}

	return false
}
