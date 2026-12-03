package server

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strings"
	"testing"
	"time"
)

const ioTimeout = 3 * time.Second

func startServer(t *testing.T) *Server {
	t.Helper()

	s := New("127.0.0.1:0")
	errCh := make(chan error, 1)
	go func() { errCh <- s.Listen() }()

	deadline := time.Now().Add(ioTimeout)
	for s.Addr() == nil {
		select {
		case err := <-errCh:
			t.Fatalf("Listen: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("server did not start listening")
		}
		time.Sleep(5 * time.Millisecond)
	}

	t.Cleanup(func() {
		_ = s.Shutdown()
		if err := <-errCh; err != nil {
			t.Errorf("Listen returned %v", err)
		}
	})
	return s
}

type testClient struct {
	t    *testing.T
	conn net.Conn
	buf  []byte
}

func dial(t *testing.T, s *Server) *testClient {
	t.Helper()

	conn, err := net.DialTimeout("tcp", s.Addr().String(), ioTimeout)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &testClient{t: t, conn: conn}
}

func (c *testClient) send(line string) {
	c.t.Helper()
	if _, err := io.WriteString(c.conn, line+"\n"); err != nil {
		c.t.Fatalf("send %q: %v", line, err)
	}
}

// expect reads until want appears and returns everything up to and including it.
func (c *testClient) expect(want string) string {
	c.t.Helper()

	tmp := make([]byte, 4096)
	for {
		if i := bytes.Index(c.buf, []byte(want)); i >= 0 {
			out := string(c.buf[:i+len(want)])
			c.buf = c.buf[i+len(want):]
			return out
		}
		_ = c.conn.SetReadDeadline(time.Now().Add(ioTimeout))
		n, err := c.conn.Read(tmp)
		c.buf = append(c.buf, tmp[:n]...)
		if err != nil {
			c.t.Fatalf("waiting for %q: %v (received %q)", want, err, c.buf)
		}
	}
}

// expectClosed reads until the server closes the connection.
func (c *testClient) expectClosed() {
	c.t.Helper()

	_ = c.conn.SetReadDeadline(time.Now().Add(ioTimeout))
	_, err := io.Copy(io.Discard, c.conn)
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		c.t.Fatal("connection was not closed by the server")
	}
}

var keyPattern = regexp.MustCompile(`access key: (\S+)\n`)

func register(t *testing.T, s *Server, name string) (*testClient, string) {
	t.Helper()

	c := dial(t, s)
	c.expect("Enter your username.\n")
	c.send(name)
	m := keyPattern.FindStringSubmatch(c.expect("\n"))
	if m == nil {
		t.Fatalf("registering %q: no access key in %q", name, c.buf)
	}
	c.expect("Type text and hit Enter.\n")
	return c, m[1]
}

func login(t *testing.T, s *Server, name, key string) *testClient {
	t.Helper()

	c := dial(t, s)
	c.expect("Enter your username.\n")
	c.send(name)
	c.expect("Enter key: ")
	c.send(key)
	return c
}

func TestBroadcastIsSanitizedAndSkipsSender(t *testing.T) {
	s := startServer(t)
	alice, _ := register(t, s, "alice")
	bob, _ := register(t, s, "bob")

	alice.send("hi \x1b[2Jthere")
	bob.expect("[alice]: hi [2Jthere\n")

	bob.send("reply")
	alice.expect("[bob]: reply\n")
	if len(alice.buf) != 0 {
		t.Fatalf("alice received unexpected data: %q", alice.buf)
	}
}

func TestLoginIsCaseInsensitiveAndKeepsRegisteredName(t *testing.T) {
	s := startServer(t)
	alice, key := register(t, s, "Alice")
	alice.send(":quit")
	alice.expect("Goodbye.\n")
	alice.expectClosed()

	bob, _ := register(t, s, "bob")
	again := login(t, s, "ALICE", key)
	again.expect("Type text and hit Enter.\n")
	again.send("back")
	bob.expect("[Alice]: back\n")
}

func TestLoginDoesNotRevealOnlineUsersWithoutKey(t *testing.T) {
	s := startServer(t)
	_, key := register(t, s, "alice")

	wrong := login(t, s, "alice", "WRONG")
	wrong.expect("Login failed.\n")
	wrong.expectClosed()

	right := login(t, s, "alice", key)
	right.expect(`User "alice" is already logged in.` + "\n")
	right.expectClosed()
}

func TestFailedLoginsAreRateLimited(t *testing.T) {
	s := startServer(t)
	register(t, s, "alice")

	for range 5 {
		c := login(t, s, "alice", "WRONG")
		c.expect("Login failed.\n")
		c.expectClosed()
	}

	c := dial(t, s)
	c.expect("Enter your username.\n")
	c.send("alice")
	c.expect("Too many failed login attempts")
	c.expectClosed()
}

func TestInvalidUsernameIsRejected(t *testing.T) {
	s := startServer(t)
	c := dial(t, s)
	c.expect("Enter your username.\n")
	c.send("bad name")
	c.expect("Username must be")
	c.expectClosed()
}

func TestOverlongLineDisconnects(t *testing.T) {
	s := startServer(t)
	c := dial(t, s)
	c.expect("Enter your username.\n")
	c.send(strings.Repeat("x", 20_000))
	c.expect("Line too long")
	c.expectClosed()
}

func TestShutdownClosesUnauthenticatedConnections(t *testing.T) {
	s := startServer(t)
	c := dial(t, s)
	c.expect("Enter your username.\n")

	start := time.Now()
	if err := s.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Shutdown took %v", elapsed)
	}
	c.expectClosed()
}

func TestSlowClientDoesNotBlockOthers(t *testing.T) {
	s := startServer(t)
	sender, _ := register(t, s, "sender")
	slow, _ := register(t, s, "slow") // never reads
	fast, _ := register(t, s, "fast")
	_ = slow

	const count = 600
	payload := strings.Repeat("y", 4000)

	received := make(chan int, 1)
	go func() {
		n := 0
		tmp := make([]byte, 64*1024)
		_ = fast.conn.SetReadDeadline(time.Now().Add(15 * time.Second))
		for n < count {
			k, err := fast.conn.Read(tmp)
			n += bytes.Count(tmp[:k], []byte("\n"))
			if err != nil {
				break
			}
		}
		received <- n
	}()

	for range count {
		sender.send(payload)
	}

	select {
	case n := <-received:
		if n != count {
			t.Fatalf("fast client received %d of %d messages", n, count)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("fast client was blocked by the slow one")
	}
}

func TestPublicKeysAreRelayed(t *testing.T) {
	s := startServer(t)
	alice, _ := register(t, s, "alice")
	bob, _ := register(t, s, "bob")

	keyA := strings.Repeat("A", 43)
	keyB := strings.Repeat("B", 42) + "E"

	alice.send(":pubkey " + keyA)
	bob.expect("Key alice " + keyA + "\n")

	// bob learns about alice again in the roster sent after his own key.
	bob.send(":pubkey " + keyB)
	alice.expect("Key bob " + keyB + "\n")
	bob.expect("Key alice " + keyA + "\n")

	bob.send(":pubkey not-a-key")
	bob.expect("Invalid public key.\n")

	sealed := "!e2e 1 bm9uY2U Y2lwaGVy bob=d3JhcA"
	alice.send(sealed)
	bob.expect("[alice]: " + sealed + "\n")

	alice.send(":quit")
	if got := alice.expect("Goodbye.\n"); got != "Goodbye.\n" {
		t.Fatalf("alice received unexpected data: %q", got)
	}
	bob.expect("Left alice\n")
}

func TestRosterFitsManyUsers(t *testing.T) {
	s := startServer(t)

	// More users than a client's send queue holds.
	const users = 80
	for i := range users {
		c, _ := register(t, s, fmt.Sprintf("user%d", i))
		c.send(":pubkey " + strings.Repeat("A", 43))
	}

	last, _ := register(t, s, "last")
	last.send(":pubkey " + strings.Repeat("A", 43))
	seen := make(map[string]bool)
	for len(seen) < users {
		fields := strings.Fields(last.expect("\n"))
		if len(fields) != 3 || fields[0] != "Key" {
			t.Fatalf("unexpected roster line %q", fields)
		}
		seen[fields[1]] = true
	}
}
