package hub

import (
	"errors"
	"log"
	"net"
	"sync"

	"github.com/yatoenough/tcpchat/server/internal/user"
	"github.com/yatoenough/tcpchat/server/internal/utils"
)

var (
	ErrHubClosed       = errors.New("hub is closed")
	ErrInvalidUsername = errors.New("username cannot be empty")
	ErrUserRegistered  = errors.New("user already registered")
	ErrUserLoggedIn    = errors.New("user is already logged in")
	ErrInvalidLogin    = errors.New("invalid username or key")
)

type client struct {
	conn net.Conn
	mu   sync.Mutex
}

type Hub struct {
	mu       sync.RWMutex
	clients  map[string]*client
	conns    map[net.Conn]string
	Store    *user.Store
	isClosed bool
}

func NewHub(userStore *user.Store) *Hub {
	return &Hub{
		clients: make(map[string]*client),
		conns:   make(map[net.Conn]string),
		Store:   userStore,
	}
}

func (h *Hub) Register(username string, conn net.Conn) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.isClosed {
		return "", ErrHubClosed
	}
	if username == "" {
		return "", ErrInvalidUsername
	}
	if h.Store.UserRegistered(username) {
		if _, ok := h.clients[username]; ok {
			return "", ErrUserLoggedIn
		}
		return "", ErrUserRegistered
	}

	key, err := h.Store.RegisterUser(username)
	if err != nil {
		return "", err
	}

	h.addClient(username, conn)
	return key, nil
}

func (h *Hub) Login(username, key string, conn net.Conn) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.isClosed {
		return ErrHubClosed
	}
	if _, loggedIn := h.clients[username]; loggedIn {
		return ErrUserLoggedIn
	}
	if !h.Store.CanLogin(username, key) {
		return ErrInvalidLogin
	}

	h.addClient(username, conn)
	return nil
}

func (h *Hub) ClientExists(conn net.Conn) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	_, exists := h.conns[conn]
	return exists
}

func (h *Hub) addClient(username string, conn net.Conn) {
	h.clients[username] = &client{conn: conn}
	h.conns[conn] = username
}

func (h *Hub) Unregister(username string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	client, ok := h.clients[username]
	if !ok {
		return
	}

	utils.Disconnect(client.conn)

	delete(h.clients, username)
	delete(h.conns, client.conn)
}

func (h *Hub) Disconnect(conn net.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()

	username, ok := h.conns[conn]
	if !ok {
		return
	}

	utils.Disconnect(conn)

	delete(h.clients, username)
	delete(h.conns, conn)
}

func (h *Hub) Broadcast(sender string, message string) {
	h.mu.RLock()
	targets := make([]*client, 0, len(h.clients))
	for user, cl := range h.clients {
		if user != sender {
			targets = append(targets, cl)
		}
	}
	h.mu.RUnlock()

	msgBytes := []byte(message)
	for _, cl := range targets {
		cl.mu.Lock()
		_, err := cl.conn.Write(msgBytes)
		cl.mu.Unlock()

		if err != nil {
			log.Printf("broadcast to %s failed: %v", cl.conn.RemoteAddr(), err)
		}
	}
}

func (h *Hub) Close() {
	h.mu.Lock()
	if h.isClosed {
		h.mu.Unlock()
		return
	}
	h.isClosed = true

	connsToClose := make([]net.Conn, 0, len(h.clients))
	for _, client := range h.clients {
		connsToClose = append(connsToClose, client.conn)
	}
	h.clients = make(map[string]*client)
	h.conns = make(map[net.Conn]string)
	h.mu.Unlock()

	var wg sync.WaitGroup

	for _, conn := range connsToClose {
		wg.Go(func() {
			utils.Disconnect(conn)
		})
	}

	wg.Wait()
}
