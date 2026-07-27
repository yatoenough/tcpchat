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
	"github.com/yatoenough/tcpchat/internal/utils"
)

func New(hub *hub.Hub) func(net.Conn) {
	return func(conn net.Conn) {
		handleConnection(hub, conn)
	}
}

func handleConnection(hub *hub.Hub, conn net.Conn) {
	defer handleDisconnect(hub, conn)
	clientAddr := conn.RemoteAddr().String()
	log.Printf("Client connected: %s", clientAddr)

	reader := bufio.NewReader(conn)
	_, err := conn.Write([]byte("Welcome! Enter your username.\n"))
	if err != nil {
		log.Printf("ERROR: Could not write to client: %v", err)
		_ = conn.Close()
		return
	}

	username, err := reader.ReadString('\n')
	if err != nil {
		if !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
			log.Printf("Read error from %s: %v", clientAddr, err)
		}
		_ = conn.Close()
		return
	}
	username = strings.TrimSpace(username)

	err = hub.RegisterWithUsername(username, conn)
	if err != nil {
		msg := fmt.Sprintf("User with username %s already registered.\n", username)
		_, err := conn.Write([]byte(msg))
		if err != nil {
			log.Printf("ERROR: Could not write to client: %v", err)
		}
		_ = conn.Close()
		return
	}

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

func handleDisconnect(hub *hub.Hub, conn net.Conn) {
	if hub.ClientExists(conn) {
		hub.Disconnect(conn)
		return
	}

	utils.Disconnect(conn)
}
