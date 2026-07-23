package handler

import (
	"errors"
	"log"
	"net"

	"github.com/yatoenough/yatonet/internal/server"
)

func New() server.ConnHandler {
	return handleConnection
}

func handleConnection(conn net.Conn) {
	defer closeConnection(conn)
	log.Printf("New connection: %s", conn.RemoteAddr())

	conn.Write([]byte("Hello, World!\n"))
}

func closeConnection(conn net.Conn) {
	if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		log.Printf("ERROR: Failed to close connection cleanly: %v", err)
	}

	log.Printf("Connection %s closed", conn.RemoteAddr())
}
