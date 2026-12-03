// Package conn manages the TCP connection to a tcpchat server.
package conn

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/yatoenough/tcpchat/client/internal/protocol"
)

const (
	dialTimeout   = 10 * time.Second
	writeTimeout  = 10 * time.Second
	maxLineLength = 64 * 1024
	eventBuffer   = 256
)

// Conn is a connection to a tcpchat server. Server output is delivered as
// protocol events on Events; the last event is always protocol.Disconnected,
// after which the channel is closed.
type Conn struct {
	conn   net.Conn
	events chan protocol.Event
	done   chan struct{}
	once   sync.Once
}

// Dial connects to the server at addr.
func Dial(ctx context.Context, addr string) (*Conn, error) {
	d := net.Dialer{Timeout: dialTimeout}
	nc, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}

	c := &Conn{
		conn:   nc,
		events: make(chan protocol.Event, eventBuffer),
		done:   make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

// Events returns the channel of server events.
func (c *Conn) Events() <-chan protocol.Event {
	return c.events
}

// Send writes one line to the server. Embedded line breaks are removed so a
// single call can never send more than one line.
func (c *Conn) Send(line string) error {
	line = strings.NewReplacer("\r", "", "\n", " ").Replace(line)

	_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	_, err := io.WriteString(c.conn, line+"\n")
	return err
}

// Close closes the connection. It is safe to call more than once.
func (c *Conn) Close() error {
	var err error
	c.once.Do(func() {
		close(c.done)
		err = c.conn.Close()
	})
	return err
}

func (c *Conn) readLoop() {
	defer close(c.events)

	scanner := bufio.NewScanner(c.conn)
	scanner.Buffer(make([]byte, 0, 4096), maxLineLength)
	scanner.Split(protocol.ScanServer)

	for scanner.Scan() {
		if !c.emit(protocol.Parse(scanner.Text())) {
			return
		}
	}

	err := scanner.Err()
	if errors.Is(err, net.ErrClosed) {
		err = nil
	}
	c.emit(protocol.Disconnected{Err: err})
}

// emit delivers ev unless the connection has been closed locally.
func (c *Conn) emit(ev protocol.Event) bool {
	select {
	case c.events <- ev:
		return true
	case <-c.done:
		return false
	}
}
