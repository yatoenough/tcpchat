// Package protocol understands the tcpchat server's line-based text protocol.
//
// The strings below mirror server/internal/handler/handler.go and
// server/internal/command/command.go. The two modules cannot share code, so
// keep them in sync when the server's wording changes.
package protocol

import (
	"strings"

	"github.com/yatoenough/tcpchat/client/internal/e2e"
)

const (
	UsernamePrompt   = "Welcome! Enter your username."
	KeyPrompt        = "Enter key: "
	RegisteredPrefix = "Registered. Your access key: "
	JoinedLine       = "Welcome! Type text and hit Enter."
	GoodbyeLine      = "Goodbye."
	// HelpHeader starts the server's :help output.
	HelpHeader = "Commands:"

	// PubkeyCommand publishes our end-to-end public key.
	PubkeyCommand = ":pubkey "
	// MaxLineLength is the longest line the server accepts, newline included.
	MaxLineLength = 16 * 1024

	peerKeyPrefix  = "Key "
	peerLeftPrefix = "Left "

	alreadyLoggedInPrefix = `User "`
	alreadyLoggedInSuffix = `" is already logged in.`
)

// errorPrefixes start the lines the server sends right before it closes the
// connection because of an authentication or session error.
var errorPrefixes = []string{
	"Username must be",
	"Registration failed.",
	"Login failed.",
	"Too many failed login attempts",
	"Line too long",
	"Timed out.",
}

// Event is something the server told the client.
type Event interface{ event() }

type (
	// PromptUsername asks the client for a username.
	PromptUsername struct{}
	// PromptKey asks the client for the access key of an existing user.
	PromptKey struct{}
	// Registered reports a new account and its access key.
	Registered struct{ Key string }
	// Joined reports that the client is now in the chat.
	Joined struct{}
	// ServerError is an authentication or session error; the server closes
	// the connection after sending it.
	ServerError struct{ Text string }
	// Chat is a message from another user.
	Chat struct{ From, Text string }
	// PeerKey announces another user's end-to-end public key.
	PeerKey struct {
		Name string
		Key  []byte
	}
	// PeerLeft reports that a user who published a key disconnected.
	PeerLeft struct{ Name string }
	// System is any other line, such as command output.
	System struct{ Text string }
	// Disconnected reports that the connection ended. Err is nil when the
	// server closed it cleanly.
	Disconnected struct{ Err error }
)

func (PromptUsername) event() {}
func (PromptKey) event()      {}
func (Registered) event()     {}
func (Joined) event()         {}
func (ServerError) event()    {}
func (Chat) event()           {}
func (PeerKey) event()        {}
func (PeerLeft) event()       {}
func (System) event()         {}
func (Disconnected) event()   {}

// Parse classifies one line (or the bare key prompt) sent by the server.
func Parse(line string) Event {
	line = Sanitize(strings.TrimRight(line, "\r\n"))

	switch {
	case line == UsernamePrompt:
		return PromptUsername{}
	case line == strings.TrimSpace(KeyPrompt) || line == KeyPrompt:
		return PromptKey{}
	case line == JoinedLine:
		return Joined{}
	case strings.HasPrefix(line, RegisteredPrefix):
		return Registered{Key: strings.TrimSpace(strings.TrimPrefix(line, RegisteredPrefix))}
	case strings.HasPrefix(line, alreadyLoggedInPrefix) && strings.HasSuffix(line, alreadyLoggedInSuffix):
		return ServerError{Text: line}
	}

	for _, prefix := range errorPrefixes {
		if strings.HasPrefix(line, prefix) {
			return ServerError{Text: line}
		}
	}

	if rest, ok := strings.CutPrefix(line, peerKeyPrefix); ok {
		if name, enc, ok := strings.Cut(rest, " "); ok && validUsername(name) {
			if key, err := e2e.DecodePublic(enc); err == nil {
				return PeerKey{Name: name, Key: key}
			}
		}
	}
	if name, ok := strings.CutPrefix(line, peerLeftPrefix); ok && validUsername(name) {
		return PeerLeft{Name: name}
	}

	if from, text, ok := parseChat(line); ok {
		return Chat{From: from, Text: text}
	}
	return System{Text: line}
}

// parseChat splits a "[name]: text" line. Names follow the server's username
// rules, which keeps ordinary lines that happen to start with "[" as System.
func parseChat(line string) (from, text string, ok bool) {
	if !strings.HasPrefix(line, "[") {
		return "", "", false
	}
	end := strings.Index(line, "]: ")
	if end < 2 {
		return "", "", false
	}
	from = line[1:end]
	if !validUsername(from) {
		return "", "", false
	}
	return from, line[end+len("]: "):], true
}

func validUsername(name string) bool {
	if name == "" || len(name) > 32 {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}
