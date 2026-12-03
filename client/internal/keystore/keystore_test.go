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
