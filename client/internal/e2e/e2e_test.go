package e2e

import (
	"errors"
	"strings"
	"testing"
)

func mustGenerate(t *testing.T) Identity {
	t.Helper()
	id, err := Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return id
}

func TestSealOpenRoundTrip(t *testing.T) {
	alice, bob, carol := mustGenerate(t), mustGenerate(t), mustGenerate(t)

	line, err := Seal("Alice", alice, "hello, world ✓", map[string][]byte{
		"bob":   bob.Public(),
		"Carol": carol.Public(),
	})
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if !strings.HasPrefix(line, Prefix) {
		t.Fatalf("sealed line %q lacks prefix", line)
	}
	if strings.Contains(line, "hello") {
		t.Fatal("sealed line contains plaintext")
	}

	for _, r := range []struct {
		name string
		id   Identity
	}{{"Bob", bob}, {"carol", carol}} {
		got, err := Open("alice", r.name, r.id, alice.Public(), line)
		if err != nil {
			t.Fatalf("Open as %s: %v", r.name, err)
		}
		if got != "hello, world ✓" {
			t.Fatalf("Open as %s = %q", r.name, got)
		}
	}
}

func TestOpenRejects(t *testing.T) {
	alice, bob, mallory := mustGenerate(t), mustGenerate(t), mustGenerate(t)
	peers := map[string][]byte{"bob": bob.Public(), "mallory": mallory.Public()}

	line, err := Seal("alice", alice, "secret", peers)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	fields := strings.Fields(line)

	// Splice another message's body under the original wraps: each wrap
	// authenticates the body it was made for.
	forged, err := Seal("alice", alice, "forged", peers)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	swapped := strings.Join(append([]string{fields[0], fields[1]}, append(strings.Fields(forged)[2:4], fields[4:]...)...), " ")

	tests := []struct {
		name      string
		sender    string
		me        string
		id        Identity
		senderPub []byte
		line      string
		want      error
	}{
		{"not a recipient", "alice", "carol", mustGenerate(t), alice.Public(), line, ErrNotRecipient},
		{"wrong sender key", "alice", "bob", bob, mallory.Public(), line, ErrDecrypt},
		{"relabeled sender", "mallory", "bob", bob, mallory.Public(), line, ErrDecrypt},
		{"tampered body", "alice", "bob", bob, alice.Public(), tamper(line, 3), ErrDecrypt},
		{"swapped body", "alice", "bob", bob, alice.Public(), swapped, ErrDecrypt},
		{"bad version", "alice", "bob", bob, alice.Public(), strings.Replace(line, Prefix+"1", Prefix+"2", 1), ErrMalformed},
		{"no prefix", "alice", "bob", bob, alice.Public(), "hello", ErrMalformed},
		{"truncated", "alice", "bob", bob, alice.Public(), Prefix + "1 AAAA", ErrMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Open(tt.sender, tt.me, tt.id, tt.senderPub, tt.line)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Open err = %v, want %v", err, tt.want)
			}
		})
	}
}

// tamper flips a character in the i-th space-separated field of line.
func tamper(line string, i int) string {
	fields := strings.Fields(line)
	f := []byte(fields[i])
	if f[0] == 'A' {
		f[0] = 'B'
	} else {
		f[0] = 'A'
	}
	fields[i] = string(f)
	return strings.Join(fields, " ")
}

func TestSealNoRecipients(t *testing.T) {
	if _, err := Seal("alice", mustGenerate(t), "hi", nil); !errors.Is(err, ErrNoRecipients) {
		t.Fatalf("Seal err = %v, want ErrNoRecipients", err)
	}
}

func TestIdentityMarshal(t *testing.T) {
	id := mustGenerate(t)
	back, err := Unmarshal(id.Marshal())
	if err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if string(back.Public()) != string(id.Public()) {
		t.Fatal("public key changed after marshal round trip")
	}
	if _, err := Unmarshal("not base64!"); err == nil {
		t.Fatal("Unmarshal accepted garbage")
	}
}

func TestPublicEncoding(t *testing.T) {
	pub := mustGenerate(t).Public()
	got, err := DecodePublic(EncodePublic(pub))
	if err != nil || string(got) != string(pub) {
		t.Fatalf("DecodePublic round trip = %x, %v", got, err)
	}
	if _, err := DecodePublic(EncodePublic(pub[:31])); err == nil {
		t.Fatal("DecodePublic accepted a short key")
	}
}

func TestFingerprint(t *testing.T) {
	a, b := mustGenerate(t).Public(), mustGenerate(t).Public()
	fa := Fingerprint(a)
	if fa != Fingerprint(a) || fa == Fingerprint(b) {
		t.Fatal("fingerprint is not a stable function of the key")
	}
	if len(strings.Fields(fa)) != 8 {
		t.Fatalf("fingerprint %q: want 8 groups", fa)
	}
}
