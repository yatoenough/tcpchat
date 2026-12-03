// Package keystore remembers access keys per server and username.
package keystore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Entry is a saved account.
type Entry struct {
	Name string `json:"name"`
	Key  string `json:"key"`
}

// Store is a JSON file of saved keys:
// {"server": {"lowercased username": {"name": ..., "key": ...}}}.
type Store struct {
	mu   sync.Mutex
	path string
	data map[string]map[string]Entry
}

// DefaultPath returns the key file location in the user's config directory.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tcpchat", "keys.json"), nil
}

// Open loads the store at path. A missing file is an empty store.
func Open(path string) (*Store, error) {
	s := &Store{path: path, data: make(map[string]map[string]Entry)}

	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if s.data == nil {
		s.data = make(map[string]map[string]Entry)
	}
	return s, nil
}

// Path returns the file the store is saved to.
func (s *Store) Path() string {
	return s.path
}

// Get returns the saved entry for username on server. Usernames are matched
// case-insensitively, like the server does.
func (s *Store) Get(server, username string) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.data[server][strings.ToLower(username)]
	return e, ok
}

// Put saves key for username on server and writes the file.
func (s *Store) Put(server, username, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.data[server] == nil {
		s.data[server] = make(map[string]Entry)
	}
	s.data[server][strings.ToLower(username)] = Entry{Name: username, Key: key}
	return s.save()
}

// save writes the file atomically with owner-only permissions.
func (s *Store) save() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".keys-*.json")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
