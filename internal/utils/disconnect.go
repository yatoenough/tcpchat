package utils

import (
	"errors"
	"log"
	"net"
)

func Disconnect(conn net.Conn) {
	if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		log.Printf("ERROR: Failed to close connection cleanly: %v", err)
	}

	log.Printf("Client disconnected: %s", conn.RemoteAddr())
}
