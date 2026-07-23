package handler

import (
	"log"
	"net"
	"sync"
)

type client struct {
	conn net.Conn
	mu   sync.Mutex
}

type Hub struct {
	mu      sync.RWMutex
	clients map[net.Conn]*client
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[net.Conn]*client),
	}
}

func (h *Hub) Register(conn net.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[conn] = &client{conn: conn}
}

func (h *Hub) Unregister(conn net.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, conn)
}

func (h *Hub) Broadcast(sender net.Conn, message string) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for c, cl := range h.clients {
		if c == sender {
			continue
		}
		cl.mu.Lock()
		_, err := c.Write([]byte(message))
		cl.mu.Unlock()
		if err != nil {
			log.Printf("ERROR: Broadcast write to %s failed: %v", c.RemoteAddr(), err)
		}
	}
}
