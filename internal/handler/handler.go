package handler

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strings"

	"github.com/yatoenough/tcpchat/internal/hub"
)

func New(hub *hub.Hub) func(net.Conn) {
	return func(conn net.Conn) {
		handleConnection(hub, conn)
	}
}

func handleConnection(hub *hub.Hub, conn net.Conn) {
	clientAddr := conn.RemoteAddr().String()
	log.Printf("Client connected: %s", clientAddr)

	reader := bufio.NewReader(conn)
	_, err := conn.Write([]byte("Welcome! Enter your username.\n"))
	if err != nil {
		log.Printf("ERROR: Could not write to client: %v", err)
		return
	}

	username, err := reader.ReadString('\n')
	if err != nil {
		if !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
			log.Printf("Read error from %s: %v", clientAddr, err)
		}
		return
	}
	username = strings.TrimSpace(username)

	hub.RegisterWithUsername(username, conn)
	defer hub.Unregister(username)

	_, err = conn.Write([]byte("Welcome! Type text and hit Enter.\n"))
	if err != nil {
		log.Printf("ERROR: Could not write to client: %v", err)
		return
	}

	for {
		message, err := reader.ReadString('\n')
		if err != nil {
			if !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
				log.Printf("Read error from %s: %v", clientAddr, err)
			}
			return
		}

		message = strings.TrimSpace(message)
		if len(message) == 0 {
			continue
		}

		response := fmt.Sprintf("[%s]: %s\n", username, message)
		hub.Broadcast(username, response)
	}
}
