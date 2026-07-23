package handler

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strings"

	"github.com/yatoenough/yatonet/internal/server"
)

func New() server.ConnHandler {
	hub := NewHub()

	return func(conn net.Conn) {
		handleConnection(hub, conn)
	}
}

func handleConnection(hub *Hub, conn net.Conn) {
	defer closeConnection(hub, conn)

	clientAddr := conn.RemoteAddr().String()
	log.Printf("Client connected: %s", clientAddr)

	hub.Register(conn)

	_, err := conn.Write([]byte("Welcome! Type text and hit Enter.\n"))
	if err != nil {
		log.Printf("ERROR: Could not write to client: %v", err)
		return
	}

	reader := bufio.NewReader(conn)

	for {
		message, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				log.Printf("EOF from %s", clientAddr)
				return
			}

			log.Printf("Read error from %s: %v", clientAddr, err)
			return
		}

		message = strings.TrimSpace(message)
		if len(message) == 0 {
			continue
		}

		response := fmt.Sprintf("[%s]: %s\n", conn.RemoteAddr(), message)
		hub.Broadcast(conn, response)
	}
}

func closeConnection(hub *Hub, conn net.Conn) {
	hub.Unregister(conn)

	if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		log.Printf("ERROR: Failed to close connection cleanly: %v", err)
	}

	log.Printf("Client disconnected: %s", conn.RemoteAddr())
}
