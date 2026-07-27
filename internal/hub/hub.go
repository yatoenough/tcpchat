package hub

import (
	"errors"
	"log"
	"net"
	"sync"
)

type client struct {
	conn net.Conn
	mu   sync.Mutex
}

type Hub struct {
	mu       sync.RWMutex
	clients  map[string]*client
	isClosed bool
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]*client),
	}
}

func (h *Hub) RegisterWithUsername(username string, conn net.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.isClosed {
		return
	}
	h.clients[username] = &client{conn: conn}
}

func (h *Hub) Unregister(username string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	client, ok := h.clients[username]
	if !ok {
		return
	}

	if err := client.conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		log.Printf("ERROR: Failed to close connection cleanly: %v", err)
	}

	log.Printf("Client disconnected: %s", client.conn.RemoteAddr())
	delete(h.clients, username)
}

func (h *Hub) Broadcast(sender string, message string) {
	h.mu.RLock()
	targets := make([]*client, 0, len(h.clients))
	for conn, cl := range h.clients {
		if conn != sender {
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
			log.Printf("ERROR: Broadcast write to %s failed: %v", cl.conn.RemoteAddr(), err)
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
	h.mu.Unlock()

	var wg sync.WaitGroup

	for _, client := range connsToClose {
		wg.Go(func() {
			err := client.Close()
			if err != nil {
				log.Printf("ERROR: Could not safely close client %s: %v\n", client.RemoteAddr(), err)
			}
		})
	}

	wg.Wait()
}
