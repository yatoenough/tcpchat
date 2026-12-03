package protocol

import (
	"bufio"
	"io"
	"reflect"
	"strings"
	"testing"
	"unicode"
)

func TestParse(t *testing.T) {
	tests := []struct {
		line string
		want Event
	}{
		{"Welcome! Enter your username.", PromptUsername{}},
		{"Enter key: ", PromptKey{}},
		{"Registered. Your access key: ABC234XYZ", Registered{Key: "ABC234XYZ"}},
		{"Welcome! Type text and hit Enter.", Joined{}},
		{"Username must be 1-32 characters: letters, digits, '_' or '-'.", ServerError{Text: "Username must be 1-32 characters: letters, digits, '_' or '-'."}},
		{"Registration failed.", ServerError{Text: "Registration failed."}},
		{"Login failed.", ServerError{Text: "Login failed."}},
		{`User "alice" is already logged in.`, ServerError{Text: `User "alice" is already logged in.`}},
		{"Too many failed login attempts. Try again later.", ServerError{Text: "Too many failed login attempts. Try again later."}},
		{"Line too long (max 4096 bytes).", ServerError{Text: "Line too long (max 4096 bytes)."}},
		{"Timed out.", ServerError{Text: "Timed out."}},
		{"[alice]: hello there", Chat{From: "alice", Text: "hello there"}},
		{"[bob_2]: [x]: nested", Chat{From: "bob_2", Text: "[x]: nested"}},
		{"[not a name]: text", System{Text: "[not a name]: text"}},
		{"[]: empty", System{Text: "[]: empty"}},
		{"Goodbye.", System{Text: "Goodbye."}},
		{"Commands:", System{Text: "Commands:"}},
		{"  :help  Show this help message.", System{Text: "  :help  Show this help message."}},
		{"[eve]: \x1b[2Jclear", Chat{From: "eve", Text: "[2Jclear"}},
		{"Key alice " + strings.Repeat("A", 43), PeerKey{Name: "alice", Key: make([]byte, 32)}},
		{"Key alice short", System{Text: "Key alice short"}},
		{"Key not+valid " + strings.Repeat("A", 43), System{Text: "Key not+valid " + strings.Repeat("A", 43)}},
		{"Left bob", PeerLeft{Name: "bob"}},
		{"Left the building!", System{Text: "Left the building!"}},
		{"[alice]: !e2e 1 a b c=d", Chat{From: "alice", Text: "!e2e 1 a b c=d"}},
	}

	for _, tt := range tests {
		if got := Parse(tt.line); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Parse(%q) = %#v, want %#v", tt.line, got, tt.want)
		}
	}
}

func scanAll(t *testing.T, r io.Reader) []string {
	t.Helper()
	s := bufio.NewScanner(r)
	s.Split(ScanServer)
	var tokens []string
	for s.Scan() {
		tokens = append(tokens, s.Text())
	}
	if err := s.Err(); err != nil {
		t.Fatalf("scan: %v", err)
	}
	return tokens
}

func TestScanServer(t *testing.T) {
	input := "Welcome! Enter your username.\nEnter key: Welcome! Type text and hit Enter.\r\n[a]: hi\npartial"
	want := []string{"Welcome! Enter your username.", "Enter key: ", "Welcome! Type text and hit Enter.", "[a]: hi", "partial"}

	if got := scanAll(t, strings.NewReader(input)); !reflect.DeepEqual(got, want) {
		t.Fatalf("tokens = %q, want %q", got, want)
	}
}

// oneByteReader returns at most one byte per Read, so the key prompt arrives
// split across many reads.
type oneByteReader struct{ r io.Reader }

func (o oneByteReader) Read(p []byte) (int, error) { return o.r.Read(p[:1]) }

func TestScanServerKeyPromptAcrossReads(t *testing.T) {
	got := scanAll(t, oneByteReader{strings.NewReader("Enter key: Login failed.\n")})
	want := []string{"Enter key: ", "Login failed."}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tokens = %q, want %q", got, want)
	}
}

func TestSanitize(t *testing.T) {
	rlo := string(rune(0x202E))
	tests := map[string]string{
		"plain":            "plain",
		"tab\there":        "tab here",
		"esc\x1b[31mred":   "esc[31mred",
		"bell\a":           "bell",
		"rtl " + rlo + "x": "rtl x",
		"bad \xff":         "bad " + string(unicode.ReplacementChar),
		"привет ✓":         "привет ✓",
	}
	for in, want := range tests {
		if got := Sanitize(in); got != want {
			t.Errorf("Sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}
