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

// ErrNoEntry is returned when updating an account that was never saved.
var ErrNoEntry = errors.New("no saved account")

// Entry is a saved account.
type Entry struct {
	Name string `json:"name"`
	Key  string `json:"key"`
	// Identity is the encoded end-to-end private key.
	Identity string `json:"identity,omitempty"`
	// Peers pins other users' end-to-end public keys, by lowercased name,
	// as first seen.
	Peers map[string]string `json:"peers,omitempty"`
}

// Store is a JSON file of saved keys:
// {"server": {"lowercased username": {"name": ..., "key": ..., ...}}}.
//
// Several clients may share the file, so it is read again before every
// lookup and change rather than trusted from when it was opened.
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
	s := &Store{path: path}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

// load reads the file into s.data. A missing file is an empty store. On
// error s.data is left unchanged.
func (s *Store) load() error {
	data := make(map[string]map[string]Entry)

	b, err := os.ReadFile(s.path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err == nil {
		if err := json.Unmarshal(b, &data); err != nil {
			return fmt.Errorf("parse %s: %w", s.path, err)
		}
		if data == nil {
			data = make(map[string]map[string]Entry)
		}
	}
	s.data = data
	return nil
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

	// If the file cannot be read now, answer from what was last read.
	_ = s.load()

	e, ok := s.data[server][strings.ToLower(username)]
	return e, ok
}

// Put saves key for username on server and writes the file. The account's
// identity and pinned peers are kept.
func (s *Store) Put(server, username, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.load(); err != nil {
		return err
	}
	if s.data[server] == nil {
		s.data[server] = make(map[string]Entry)
	}
	id := strings.ToLower(username)
	e := s.data[server][id]
	e.Name, e.Key = username, key
	s.data[server][id] = e
	return s.save()
}

// PutIdentity saves the end-to-end identity of a saved account.
func (s *Store) PutIdentity(server, username, identity string) error {
	return s.update(server, username, func(e *Entry) { e.Identity = identity })
}

// PinPeer records peer's public key for a saved account.
func (s *Store) PinPeer(server, username, peer, key string) error {
	return s.update(server, username, func(e *Entry) {
		if e.Peers == nil {
			e.Peers = make(map[string]string)
		}
		e.Peers[strings.ToLower(peer)] = key
	})
}

func (s *Store) update(server, username string, change func(*Entry)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.load(); err != nil {
		return err
	}
	id := strings.ToLower(username)
	e, ok := s.data[server][id]
	if !ok {
		return ErrNoEntry
	}
	change(&e)
	s.data[server][id] = e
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
