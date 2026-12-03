package conn

import (
	"bufio"
	"context"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yatoenough/tcpchat/client/internal/protocol"
)

// fakeServer accepts one connection and runs script on it.
func fakeServer(t *testing.T, script func(c net.Conn, r *bufio.Reader)) string {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		script(c, bufio.NewReader(c))
	}()
	return ln.Addr().String()
}

func dial(t *testing.T, addr string) *Conn {
	t.Helper()
	c, err := Dial(context.Background(), addr)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func next(t *testing.T, c *Conn) protocol.Event {
	t.Helper()
	select {
	case ev, ok := <-c.Events():
		if !ok {
			t.Fatal("events channel closed")
		}
		return ev
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for an event")
	}
	return nil
}

func expectEvent(t *testing.T, c *Conn, want protocol.Event) {
	t.Helper()
	if got := next(t, c); !reflect.DeepEqual(got, want) {
		t.Fatalf("event = %#v, want %#v", got, want)
	}
}

func readLine(r *bufio.Reader) string {
	s, _ := r.ReadString('\n')
	return strings.TrimRight(s, "\n")
}

func TestRegisterFlow(t *testing.T) {
	got := make(chan string, 2)
	addr := fakeServer(t, func(c net.Conn, r *bufio.Reader) {
		_, _ = c.Write([]byte("Welcome! Enter your username.\n"))
		got <- readLine(r)
		_, _ = c.Write([]byte("Registered. Your access key: KEY123\nWelcome! Type text and hit Enter.\n[bob]: hi\n"))
		got <- readLine(r)
	})

	c := dial(t, addr)
	expectEvent(t, c, protocol.PromptUsername{})
	if err := c.Send("alice"); err != nil {
		t.Fatal(err)
	}
	if u := <-got; u != "alice" {
		t.Fatalf("server got username %q", u)
	}
	expectEvent(t, c, protocol.Registered{Key: "KEY123"})
	expectEvent(t, c, protocol.Joined{})
	expectEvent(t, c, protocol.Chat{From: "bob", Text: "hi"})

	if err := c.Send("multi\nline"); err != nil {
		t.Fatal(err)
	}
	if m := <-got; m != "multi line" {
		t.Fatalf("server got %q, want newlines removed", m)
	}
	expectEvent(t, c, protocol.Disconnected{})
}

func TestLoginFlowAndServerError(t *testing.T) {
	got := make(chan string, 2)
	addr := fakeServer(t, func(c net.Conn, r *bufio.Reader) {
		_, _ = c.Write([]byte("Welcome! Enter your username.\n"))
		got <- readLine(r)
		_, _ = c.Write([]byte("Enter key: "))
		got <- readLine(r)
		_, _ = c.Write([]byte("Login failed.\n"))
	})

	c := dial(t, addr)
	expectEvent(t, c, protocol.PromptUsername{})
	_ = c.Send("alice")
	<-got
	expectEvent(t, c, protocol.PromptKey{})
	_ = c.Send("WRONG")
	if k := <-got; k != "WRONG" {
		t.Fatalf("server got key %q", k)
	}
	expectEvent(t, c, protocol.ServerError{Text: "Login failed."})
	expectEvent(t, c, protocol.Disconnected{})

	if _, ok := <-c.Events(); ok {
		t.Fatal("events channel not closed after Disconnected")
	}
}

func TestCloseStopsReader(t *testing.T) {
	addr := fakeServer(t, func(c net.Conn, r *bufio.Reader) {
		for range 1000 {
			if _, err := c.Write([]byte("[bob]: spam\n")); err != nil {
				return
			}
		}
		time.Sleep(time.Second)
	})

	c := dial(t, addr)
	next(t, c)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	_ = c.Close() // second close is a no-op

	deadline := time.After(3 * time.Second)
	for {
		select {
		case _, ok := <-c.Events():
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("reader did not stop after Close")
		}
	}
}
