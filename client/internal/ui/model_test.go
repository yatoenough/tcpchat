package ui

import (
	"bufio"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/yatoenough/tcpchat/client/internal/e2e"
	"github.com/yatoenough/tcpchat/client/internal/keystore"
	"github.com/yatoenough/tcpchat/client/internal/protocol"
)

// script drives one server-side connection.
type script func(t *testing.T, c net.Conn, r *bufio.Reader)

// fakeServer serves each accepted connection with the next script.
func fakeServer(t *testing.T, scripts ...script) string {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for _, s := range scripts {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s(t, c, bufio.NewReader(c))
			_ = c.Close()
		}
	}()
	return ln.Addr().String()
}

func say(c net.Conn, s string) { _, _ = c.Write([]byte(s)) }

func hear(r *bufio.Reader) string {
	line, _ := r.ReadString('\n')
	return strings.TrimRight(line, "\n")
}

// harness runs the model's command loop the way tea.Program would.
type harness struct {
	t     *testing.T
	m     Model
	msgs  chan tea.Msg
	quits bool
}

func newHarness(t *testing.T, opts Options) *harness {
	h := &harness{t: t, m: New(opts), msgs: make(chan tea.Msg, 64)}
	return h
}

func (h *harness) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		if msg := cmd(); msg != nil {
			h.msgs <- msg
		}
	}()
}

func (h *harness) send(msg tea.Msg) {
	switch msg := msg.(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			h.run(c)
		}
		return
	case tea.QuitMsg:
		h.quits = true
		return
	}
	model, cmd := h.m.Update(msg)
	h.m = model.(Model)
	h.run(cmd)
}

// until processes messages until cond holds.
func (h *harness) until(desc string, cond func(m Model) bool) {
	h.t.Helper()
	deadline := time.After(3 * time.Second)
	for !cond(h.m) {
		select {
		case msg := <-h.msgs:
			h.send(msg)
		case <-deadline:
			h.t.Fatalf("timed out waiting for %s (state %d, loginErr %q, lines %q)", desc, h.m.state, h.m.loginErr, h.m.lines)
		}
	}
}

func (h *harness) press(code rune) { h.send(tea.KeyPressMsg{Code: code}) }

func (h *harness) linesContain(sub string) bool {
	for _, l := range h.m.lines {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

func openStore(t *testing.T) *keystore.Store {
	t.Helper()
	s, err := keystore.Open(filepath.Join(t.TempDir(), "keys.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRegisterChatAndQuit(t *testing.T) {
	bob, err := e2e.Generate()
	if err != nil {
		t.Fatal(err)
	}

	got := make(chan string, 4)
	addr := fakeServer(t, func(t *testing.T, c net.Conn, r *bufio.Reader) {
		say(c, "Welcome! Enter your username.\n")
		got <- hear(r)
		say(c, "Registered. Your access key: NEWKEY\nWelcome! Type text and hit Enter.\n[bob]: hey alice\n")
		got <- hear(r)
		say(c, "Key bob "+e2e.EncodePublic(bob.Public())+"\n")
		got <- hear(r)
		got <- hear(r)
		say(c, "Goodbye.\n")
	})

	keys := openStore(t)
	h := newHarness(t, Options{Addr: addr, Username: "alice", Keys: keys})
	h.press(tea.KeyEnter)
	h.until("chat", func(m Model) bool { return m.state == stateChat })

	if u := <-got; u != "alice" {
		t.Fatalf("server got username %q", u)
	}
	e, ok := keys.Get(addr, "alice")
	if !ok || e.Key != "NEWKEY" || e.Identity == "" {
		t.Fatalf("key or identity not saved: %+v %v", e, ok)
	}
	alice, err := e2e.Unmarshal(e.Identity)
	if err != nil {
		t.Fatal(err)
	}
	if k := <-got; k != protocol.PubkeyCommand+e2e.EncodePublic(alice.Public()) {
		t.Fatalf("server got %q, want the saved identity's public key", k)
	}
	h.until("bob's message", func(Model) bool { return h.linesContain("hey alice") })
	if !h.linesContain("[unencrypted]") {
		t.Fatal("plaintext message not marked as unencrypted")
	}
	if !h.linesContain("NEWKEY") {
		t.Fatal("access key not shown to the user")
	}
	h.until("bob's key", func(m Model) bool { return m.e2e.trusted() == 1 })
	if pinned, _ := keys.Get(addr, "alice"); pinned.Peers["bob"] != e2e.EncodePublic(bob.Public()) {
		t.Fatalf("bob's key not pinned: %+v", pinned.Peers)
	}

	h.m.msgInput.SetValue("hello bob")
	h.press(tea.KeyEnter)
	sealed := <-got
	if strings.Contains(sealed, "hello") {
		t.Fatalf("server got plaintext %q", sealed)
	}
	if text, err := e2e.Open("alice", "bob", bob, alice.Public(), sealed); err != nil || text != "hello bob" {
		t.Fatalf("bob decrypted %q, %v", text, err)
	}
	if !h.linesContain("hello bob") {
		t.Fatal("own message not shown")
	}

	h.m.msgInput.SetValue(":quit")
	h.press(tea.KeyEnter)
	if m := <-got; m != ":quit" {
		t.Fatalf("server got %q", m)
	}
	h.until("quit", func(Model) bool { return h.quits })
}

// joinWithPeer registers alice on a fake server and returns the harness
// once the chat is joined. The server sends extra after alice's key.
func joinWithPeer(t *testing.T, keys *keystore.Store, extra func(c net.Conn)) *harness {
	t.Helper()
	addr := fakeServer(t, func(t *testing.T, c net.Conn, r *bufio.Reader) {
		say(c, "Welcome! Enter your username.\n")
		hear(r)
		say(c, "Registered. Your access key: K\nWelcome! Type text and hit Enter.\n")
		hear(r) // :pubkey
		extra(c)
		hear(r) // keep the connection open until the client sends again
	})
	h := newHarness(t, Options{Addr: addr, Username: "alice", Keys: keys})
	h.press(tea.KeyEnter)
	h.until("chat", func(m Model) bool { return m.state == stateChat })
	return h
}

func TestIncomingMessageIsDecrypted(t *testing.T) {
	bob, _ := e2e.Generate()
	keys := openStore(t)
	h := joinWithPeer(t, keys, func(c net.Conn) {
		say(c, "Key bob "+e2e.EncodePublic(bob.Public())+"\n")
		// Wait for alice's identity to be saved, then seal for it.
		var alice e2e.Identity
		for {
			e, _ := keys.Get(c.LocalAddr().String(), "alice")
			if id, err := e2e.Unmarshal(e.Identity); err == nil {
				alice = id
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		line, _ := e2e.Seal("bob", bob, "secret \x1b[2Jplan", map[string][]byte{"alice": alice.Public()})
		say(c, "[bob]: "+line+"\n")
		say(c, "[mallory]: "+line+"\n")
	})

	h.until("decrypted message", func(Model) bool { return h.linesContain("secret [2Jplan") })
	if h.linesContain("\x1b[2J") {
		t.Fatal("decrypted text was not sanitized")
	}
	h.until("mallory's message", func(Model) bool { return h.linesContain("Could not decrypt a message from mallory") })
}

func TestChangedKeyIsNotTrusted(t *testing.T) {
	old, _ := e2e.Generate()
	replaced, _ := e2e.Generate()
	addr := fakeServer(t, func(t *testing.T, c net.Conn, r *bufio.Reader) {
		say(c, "Welcome! Enter your username.\n")
		hear(r)
		say(c, "Enter key: ")
		hear(r)
		say(c, "Welcome! Type text and hit Enter.\n")
		hear(r) // :pubkey
		say(c, "Key bob "+e2e.EncodePublic(replaced.Public())+"\n")
		hear(r)
	})
	keys := openStore(t)
	_ = keys.Put(addr, "alice", "K")
	_ = keys.PinPeer(addr, "alice", "bob", e2e.EncodePublic(old.Public()))

	h := newHarness(t, Options{Addr: addr, Username: "alice", Keys: keys})
	h.press(tea.KeyEnter)
	h.until("key change warning", func(Model) bool { return h.linesContain("encryption key changed") })

	h.m.msgInput.SetValue("hi")
	h.press(tea.KeyEnter)
	if !h.linesContain("Not sent: no one to send to") {
		t.Fatalf("message sent to an untrusted key; lines %q", h.m.lines)
	}
	if h.m.msgInput.Value() != "hi" {
		t.Fatal("unsent message was cleared from the input")
	}

	h.m.msgInput.SetValue(":trust bob")
	h.press(tea.KeyEnter)
	if h.m.e2e.trusted() != 1 {
		t.Fatal(":trust did not trust bob's new key")
	}
	if e, _ := keys.Get(h.m.addr, "alice"); e.Peers["bob"] != e2e.EncodePublic(replaced.Public()) {
		t.Fatalf("new key not pinned: %+v", e.Peers)
	}
}

func TestSavedKeyLogsInAutomatically(t *testing.T) {
	got := make(chan string, 2)
	addr := fakeServer(t, func(t *testing.T, c net.Conn, r *bufio.Reader) {
		say(c, "Welcome! Enter your username.\n")
		got <- hear(r)
		say(c, "Enter key: ")
		got <- hear(r)
		say(c, "Welcome! Type text and hit Enter.\n")
		time.Sleep(time.Second)
	})

	keys := openStore(t)
	if err := keys.Put(addr, "Alice", "SAVED"); err != nil {
		t.Fatal(err)
	}

	h := newHarness(t, Options{Addr: addr, Username: "ALICE", Keys: keys})
	h.press(tea.KeyEnter)
	h.until("chat", func(m Model) bool { return m.state == stateChat })

	<-got
	if k := <-got; k != "SAVED" {
		t.Fatalf("server got key %q, want the saved one", k)
	}
	if h.m.username != "Alice" {
		t.Fatalf("username = %q, want registered spelling Alice", h.m.username)
	}
}

func TestRejectedSavedKeyAsksForKey(t *testing.T) {
	got := make(chan string, 4)
	addr := fakeServer(t,
		func(t *testing.T, c net.Conn, r *bufio.Reader) {
			say(c, "Welcome! Enter your username.\n")
			hear(r)
			say(c, "Enter key: ")
			got <- hear(r)
			say(c, "Login failed.\n")
		},
		func(t *testing.T, c net.Conn, r *bufio.Reader) {
			say(c, "Welcome! Enter your username.\n")
			hear(r)
			say(c, "Enter key: ")
			got <- hear(r)
			say(c, "Welcome! Type text and hit Enter.\n")
			time.Sleep(time.Second)
		},
	)

	keys := openStore(t)
	_ = keys.Put(addr, "alice", "STALE")

	h := newHarness(t, Options{Addr: addr, Username: "alice", Keys: keys})
	h.press(tea.KeyEnter)
	h.until("login error", func(m Model) bool { return m.state == stateLogin && m.loginErr != "" })
	if !strings.Contains(h.m.loginErr, "saved key was rejected") {
		t.Fatalf("loginErr = %q", h.m.loginErr)
	}
	if k := <-got; k != "STALE" {
		t.Fatalf("first attempt sent %q", k)
	}

	h.press(tea.KeyEnter)
	h.until("key prompt", func(m Model) bool { return m.state == stateKeyEntry })
	h.m.keyInput.SetValue("RIGHT")
	h.press(tea.KeyEnter)
	h.until("chat", func(m Model) bool { return m.state == stateChat })

	if k := <-got; k != "RIGHT" {
		t.Fatalf("second attempt sent %q", k)
	}
	if e, _ := keys.Get(addr, "alice"); e.Key != "RIGHT" {
		t.Fatalf("typed key not saved, store has %q", e.Key)
	}
}

func TestServerDisconnectEndsChat(t *testing.T) {
	addr := fakeServer(t, func(t *testing.T, c net.Conn, r *bufio.Reader) {
		say(c, "Welcome! Enter your username.\n")
		hear(r)
		say(c, "Registered. Your access key: K\nWelcome! Type text and hit Enter.\n")
		time.Sleep(100 * time.Millisecond)
	})

	h := newHarness(t, Options{Addr: addr, Username: "alice", Keys: openStore(t)})
	h.press(tea.KeyEnter)
	h.until("ended", func(m Model) bool { return m.state == stateEnded })
	if h.quits {
		t.Fatal("quit without the user asking")
	}
	h.press('q')
	h.until("quit", func(Model) bool { return h.quits })
}

func TestServerErrorReturnsToLogin(t *testing.T) {
	addr := fakeServer(t, func(t *testing.T, c net.Conn, r *bufio.Reader) {
		say(c, "Welcome! Enter your username.\n")
		hear(r)
		say(c, "Username must be 1-32 characters: letters, digits, '_' or '-'.\n")
	})

	h := newHarness(t, Options{Addr: addr, Username: "bad", Keys: openStore(t)})
	h.press(tea.KeyEnter)
	h.until("login error", func(m Model) bool { return m.state == stateLogin && m.loginErr != "" })
	if !strings.HasPrefix(h.m.loginErr, "Username must be") {
		t.Fatalf("loginErr = %q", h.m.loginErr)
	}
}

func TestConnectErrorReturnsToLogin(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close() // nothing listens here now

	h := newHarness(t, Options{Addr: addr, Username: "alice"})
	h.press(tea.KeyEnter)
	h.until("login error", func(m Model) bool { return m.state == stateLogin && m.loginErr != "" })
	if !strings.HasPrefix(h.m.loginErr, "Could not connect") {
		t.Fatalf("loginErr = %q", h.m.loginErr)
	}
}

func TestEmptyUsernameIsRejectedLocally(t *testing.T) {
	h := newHarness(t, Options{Addr: "127.0.0.1:1"})
	h.press(tea.KeyEnter)
	if h.m.state != stateLogin || h.m.loginErr == "" {
		t.Fatalf("state %d, loginErr %q", h.m.state, h.m.loginErr)
	}
}

func TestChatViewFitsWindow(t *testing.T) {
	for _, w := range []int{12, 30, 80} {
		h := newHarness(t, Options{Addr: "localhost:6767", Username: "alice"})
		h.send(tea.WindowSizeMsg{Width: w, Height: 9})
		h.m.state = stateChat
		h.m.addLine(chatLine("bob", "some long message that wraps a few times over"))
		if n := strings.Count(h.m.View().Content, "\n") + 1; n != 9 {
			t.Errorf("width %d: view has %d lines, want 9", w, n)
		}
	}
}

func TestHelpListsClientCommands(t *testing.T) {
	h := joinWithPeer(t, openStore(t), func(c net.Conn) {
		say(c, "Commands:\n  :help          Show this help message.\n")
	})
	h.until("help", func(Model) bool { return h.linesContain("Show this help") })

	var got []string
	for _, l := range h.m.lines {
		if strings.Contains(l, "Commands:") || strings.Contains(l, ":trust") || strings.Contains(l, "Show this help") {
			got = append(got, l)
		}
	}
	if len(got) != 3 || !strings.Contains(got[0], "Commands:") || !strings.Contains(got[1], ":trust <name>") {
		t.Fatalf("help lines = %q; want :trust listed right after the header", got)
	}
}
