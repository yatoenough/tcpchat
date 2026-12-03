package hub

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/yatoenough/tcpchat/server/internal/user"
)

const (
	// sendBufferSize is how many outgoing messages may be queued for a client
	// before it is considered too slow and disconnected.
	sendBufferSize = 64
	writeTimeout   = 10 * time.Second
)

var (
	ErrHubClosed      = errors.New("hub is closed")
	ErrUserRegistered = errors.New("user already registered")
	ErrUserLoggedIn   = errors.New("user is already logged in")
	ErrInvalidLogin   = errors.New("invalid username or key")
	ErrNotLoggedIn    = errors.New("connection is not logged in")
)

type client struct {
	name   string
	conn   net.Conn
	send   chan []byte
	done   chan struct{}
	pubKey string // encoded end-to-end public key, empty until published
}

// writeLoop delivers queued messages to the client so that a slow reader
// never blocks the goroutine that broadcasts a message.
func (c *client) writeLoop() {
	for {
		select {
		case msg := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if _, err := c.conn.Write(msg); err != nil {
				slog.Warn("write failed", "remote", c.conn.RemoteAddr(), "err", err)
				// Closing the connection unblocks the reader, whose
				// cleanup removes the client from the hub.
				_ = c.conn.Close()
				return
			}
		case <-c.done:
			return
		}
	}
}

type Hub struct {
	mu       sync.RWMutex
	clients  map[string]*client // keyed by normalized username
	conns    map[net.Conn]*client
	store    *user.Store
	isClosed bool
}

func NewHub(userStore *user.Store) *Hub {
	return &Hub{
		clients: make(map[string]*client),
		conns:   make(map[net.Conn]*client),
		store:   userStore,
	}
}

// Register creates a new account for username and joins conn to the chat.
// It returns the generated access key. If the username is taken it returns
// ErrUserRegistered and the caller should ask for a key and call Login.
func (h *Hub) Register(username string, conn net.Conn) (string, error) {
	if err := user.ValidateUsername(username); err != nil {
		return "", err
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.isClosed {
		return "", ErrHubClosed
	}
	if h.store.UserRegistered(username) {
		return "", ErrUserRegistered
	}

	key, err := h.store.RegisterUser(username)
	if err != nil {
		if errors.Is(err, user.ErrUsernameRegistered) {
			return "", ErrUserRegistered
		}
		return "", err
	}

	h.addClient(username, conn)
	return key, nil
}

// Login joins conn to the chat as an existing user. It returns the username
// as it was registered.
func (h *Hub) Login(username, key string, conn net.Conn) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.isClosed {
		return "", ErrHubClosed
	}
	// Check the key first so that callers without it cannot learn who is online.
	name, ok := h.store.CanLogin(username, key)
	if !ok {
		return "", ErrInvalidLogin
	}
	if _, loggedIn := h.clients[user.Normalize(name)]; loggedIn {
		return "", ErrUserLoggedIn
	}

	h.addClient(name, conn)
	return name, nil
}

func (h *Hub) addClient(name string, conn net.Conn) {
	c := &client{
		name: name,
		conn: conn,
		send: make(chan []byte, sendBufferSize),
		done: make(chan struct{}),
	}
	h.clients[user.Normalize(name)] = c
	h.conns[conn] = c
	go c.writeLoop()
}

// Remove takes conn out of the chat and stops its writer. It does not close
// the connection. It reports whether conn belonged to a logged-in client.
func (h *Hub) Remove(conn net.Conn) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	c, ok := h.conns[conn]
	if !ok {
		return false
	}

	delete(h.clients, user.Normalize(c.name))
	delete(h.conns, conn)
	close(c.done)

	if c.pubKey != "" {
		h.announce(c, []byte(fmt.Sprintf("Left %s\n", c.name)))
	}
	return true
}

// PublishKey sets the end-to-end public key of the client on conn. The key
// is announced to every other client as "Key <name> <key>", and the client
// is sent the same line for every other user who has published one, as a
// single queued message so a large roster cannot overflow its queue. Key
// lines and departures all go through the clients' send queues, so each
// client sees them in a consistent order.
func (h *Hub) PublishKey(conn net.Conn, key string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	c, ok := h.conns[conn]
	if !ok {
		return ErrNotLoggedIn
	}
	c.pubKey = key
	h.announce(c, []byte(fmt.Sprintf("Key %s %s\n", c.name, key)))

	var roster []byte
	for _, other := range h.clients {
		if other != c && other.pubKey != "" {
			roster = fmt.Appendf(roster, "Key %s %s\n", other.name, other.pubKey)
		}
	}
	if len(roster) > 0 {
		h.queue(c, roster)
	}
	return nil
}

// Broadcast queues message for every logged-in client except sender.
// Clients whose queue is full are disconnected.
func (h *Hub) Broadcast(sender string, message string) {
	msg := []byte(message)
	senderID := user.Normalize(sender)

	h.mu.RLock()
	defer h.mu.RUnlock()

	for id, c := range h.clients {
		if id != senderID {
			h.queue(c, msg)
		}
	}
}

// announce queues msg for every logged-in client except from. The caller
// must hold h.mu.
func (h *Hub) announce(from *client, msg []byte) {
	for _, c := range h.clients {
		if c != from {
			h.queue(c, msg)
		}
	}
}

// queue hands msg to c's writer without blocking. A client whose queue is
// full is disconnected. The caller must hold h.mu.
func (h *Hub) queue(c *client, msg []byte) {
	select {
	case c.send <- msg:
	default:
		slog.Warn("client too slow, disconnecting", "remote", c.conn.RemoteAddr())
		_ = c.conn.Close()
	}
}

// Close disconnects every client and makes the hub reject new ones.
func (h *Hub) Close() {
	h.mu.Lock()
	if h.isClosed {
		h.mu.Unlock()
		return
	}
	h.isClosed = true

	clients := make([]*client, 0, len(h.conns))
	for _, c := range h.conns {
		clients = append(clients, c)
		close(c.done)
	}
	h.clients = make(map[string]*client)
	h.conns = make(map[net.Conn]*client)
	h.mu.Unlock()

	for _, c := range clients {
		_ = c.conn.Close()
	}
}
