package handler

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/yatoenough/tcpchat/server/internal/command"
	"github.com/yatoenough/tcpchat/server/internal/hub"
	"github.com/yatoenough/tcpchat/server/internal/ratelimit"
	"github.com/yatoenough/tcpchat/server/internal/user"
)

const (
	usernamePrompt = "Welcome! Enter your username.\n"
	keyPrompt      = "Enter key: "
	chatPrompt     = "Welcome! Type text and hit Enter.\n"

	// pubkeyCommand publishes the client's end-to-end public key: a 32-byte
	// X25519 key in unpadded base64url.
	pubkeyCommand = ":pubkey "
	publicKeySize = 32

	// MaxLineLength is the longest line, in bytes, a client may send.
	// Encrypted messages carry a wrapped key per recipient, so they are
	// much longer than the text they hold.
	MaxLineLength = 16 * 1024

	authTimeout  = time.Minute      // per prompt before logging in
	idleTimeout  = 30 * time.Minute // between messages once logged in
	writeTimeout = 10 * time.Second

	maxLoginFailures   = 5
	loginFailureWindow = time.Minute
)

func New(h *hub.Hub) func(net.Conn) {
	limiter := ratelimit.New(maxLoginFailures, loginFailureWindow)

	return func(conn net.Conn) {
		scanner := bufio.NewScanner(conn)
		scanner.Buffer(make([]byte, 0, 512), MaxLineLength)

		s := &session{hub: h, conn: conn, scanner: scanner, limiter: limiter}
		s.run()
	}
}

type session struct {
	hub     *hub.Hub
	conn    net.Conn
	scanner *bufio.Scanner
	limiter *ratelimit.Limiter
}

func (s *session) run() {
	defer s.disconnect()
	slog.Info("client connected", "remote", s.conn.RemoteAddr())

	if err := s.write(usernamePrompt); err != nil {
		return
	}

	username, err := s.readLine(authTimeout)
	if err != nil {
		return
	}

	key, err := s.hub.Register(username, s.conn)
	if err != nil {
		switch {
		case errors.Is(err, hub.ErrUserRegistered):
			s.login(username)
		case errors.Is(err, user.ErrInvalidUsername):
			_ = s.write("Username must be 1-32 characters: letters, digits, '_' or '-'.\n")
		default:
			slog.Error("registration failed", "username", username, "err", err)
			_ = s.write("Registration failed.\n")
		}
		return
	}

	if err := s.write(fmt.Sprintf("Registered. Your access key: %s\n", key)); err != nil {
		return
	}
	s.chat(username)
}

func (s *session) login(username string) {
	ip := remoteIP(s.conn)
	if !s.limiter.Allowed(ip) {
		_ = s.write("Too many failed login attempts. Try again later.\n")
		return
	}

	if err := s.write(keyPrompt); err != nil {
		return
	}

	key, err := s.readLine(authTimeout)
	if err != nil {
		return
	}

	name, err := s.hub.Login(username, key, s.conn)
	if err != nil {
		switch {
		case errors.Is(err, hub.ErrUserLoggedIn):
			_ = s.write(fmt.Sprintf("User %q is already logged in.\n", username))
		case errors.Is(err, hub.ErrInvalidLogin):
			s.limiter.Fail(ip)
			_ = s.write("Login failed.\n")
		default:
			_ = s.write("Login failed.\n")
		}
		return
	}

	s.chat(name)
}

func (s *session) chat(username string) {
	if err := s.write(chatPrompt); err != nil {
		return
	}

	for {
		message, err := s.readLine(idleTimeout)
		if err != nil {
			return
		}

		if message == "" {
			continue
		}

		if arg, ok := strings.CutPrefix(message, pubkeyCommand); ok {
			if err := s.publishKey(arg); err != nil {
				return
			}
			continue
		}

		if result := command.Parse(message); result.Handled {
			if result.Response != "" {
				if err := s.write(result.Response); err != nil {
					return
				}
			}
			if result.Quit {
				return
			}
			continue
		}

		s.hub.Broadcast(username, fmt.Sprintf("[%s]: %s\n", username, message))
	}
}

// publishKey validates and publishes an end-to-end public key. It returns
// an error only if the connection failed.
func (s *session) publishKey(arg string) error {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(arg))
	if err != nil || len(raw) != publicKeySize {
		return s.write("Invalid public key.\n")
	}
	if err := s.hub.PublishKey(s.conn, base64.RawURLEncoding.EncodeToString(raw)); err != nil {
		return s.write("Could not publish key.\n")
	}
	return nil
}

func (s *session) disconnect() {
	s.hub.Remove(s.conn)

	if err := s.conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		slog.Warn("close connection failed", "remote", s.conn.RemoteAddr(), "err", err)
	}
	slog.Info("client disconnected", "remote", s.conn.RemoteAddr())
}

// readLine reads one line, waiting at most timeout. The line is sanitized
// and trimmed of surrounding whitespace.
func (s *session) readLine(timeout time.Duration) (string, error) {
	_ = s.conn.SetReadDeadline(time.Now().Add(timeout))

	if !s.scanner.Scan() {
		err := s.scanner.Err()
		switch {
		case err == nil:
			return "", io.EOF
		case errors.Is(err, bufio.ErrTooLong):
			_ = s.write(fmt.Sprintf("Line too long (max %d bytes).\n", MaxLineLength))
		case errors.Is(err, os.ErrDeadlineExceeded):
			_ = s.write("Timed out.\n")
		case !errors.Is(err, net.ErrClosed):
			slog.Warn("read failed", "remote", s.conn.RemoteAddr(), "err", err)
		}
		return "", err
	}

	return strings.TrimSpace(Sanitize(s.scanner.Text())), nil
}

func (s *session) write(message string) error {
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if _, err := io.WriteString(s.conn, message); err != nil {
		if !errors.Is(err, net.ErrClosed) {
			slog.Warn("write failed", "remote", s.conn.RemoteAddr(), "err", err)
		}
		return err
	}
	return nil
}

// Sanitize makes client input safe to show on other terminals: invalid UTF-8
// is replaced, tabs become spaces, and control and bidirectional formatting
// characters (which can inject terminal escape sequences or disguise text)
// are removed.
func Sanitize(s string) string {
	s = strings.ToValidUTF8(s, "�")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, s)
}

func remoteIP(conn net.Conn) string {
	addr := conn.RemoteAddr().String()
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}
