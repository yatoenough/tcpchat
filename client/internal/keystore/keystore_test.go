package keystore

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "keys.json")

	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open missing file: %v", err)
	}
	if _, ok := s.Get("localhost:6767", "alice"); ok {
		t.Fatal("empty store returned an entry")
	}

	if err := s.Put("localhost:6767", "Alice", "KEY1"); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := s.Put("other:1", "alice", "KEY2"); err != nil {
		t.Fatalf("Put: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	e, ok := reopened.Get("localhost:6767", "ALICE")
	if !ok || e.Key != "KEY1" || e.Name != "Alice" {
		t.Fatalf("Get = %+v, %v; want Alice/KEY1", e, ok)
	}
	if e, _ := reopened.Get("other:1", "alice"); e.Key != "KEY2" {
		t.Fatalf("keys of different servers mixed up: %+v", e)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("file mode = %o, want 600", perm)
		}
	}

	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("temporary files left behind: %v", entries)
	}
}

func TestOpenRejectsCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("Open accepted a corrupt file")
	}
}

func TestIdentityAndPeers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.json")
	if err := os.WriteFile(path, []byte(`{"srv":{"alice":{"name":"Alice","key":"K1"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open file without identities: %v", err)
	}
	if err := s.PutIdentity("srv", "bob", "ID"); err != ErrNoEntry {
		t.Fatalf("PutIdentity for unknown account = %v, want ErrNoEntry", err)
	}
	if err := s.PutIdentity("srv", "ALICE", "ID"); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	if err := s.PinPeer("srv", "alice", "Bob", "PUB"); err != nil {
		t.Fatalf("PinPeer: %v", err)
	}
	// A new access key must not drop the identity or pins.
	if err := s.Put("srv", "Alice", "K2"); err != nil {
		t.Fatalf("Put: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	e, _ := reopened.Get("srv", "alice")
	if e.Key != "K2" || e.Identity != "ID" || e.Peers["bob"] != "PUB" {
		t.Fatalf("Get = %+v; want key K2, identity ID, peer bob pinned", e)
	}
}

func TestSharedFileKeepsOtherClientsChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.json")

	// Two clients open the file before either saves anything.
	a, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := a.Put("srv", "alice", "KA"); err != nil {
		t.Fatal(err)
	}
	if err := b.Put("srv", "bob", "KB"); err != nil {
		t.Fatal(err)
	}
	if err := a.PinPeer("srv", "alice", "bob", "PUB"); err != nil {
		t.Fatal(err)
	}

	if e, ok := a.Get("srv", "bob"); !ok || e.Key != "KB" {
		t.Fatalf("a does not see bob saved by b: %+v %v", e, ok)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if e, _ := reopened.Get("srv", "bob"); e.Key != "KB" {
		t.Fatalf("bob's key was overwritten: %+v", e)
	}
	if e, _ := reopened.Get("srv", "alice"); e.Key != "KA" || e.Peers["bob"] != "PUB" {
		t.Fatalf("alice's entry lost: %+v", e)
	}
}
