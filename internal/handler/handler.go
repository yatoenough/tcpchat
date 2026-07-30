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

func handleConnection(h *hub.Hub, conn net.Conn) {
	defer handleDisconnect(h, conn)
	log.Printf("Client connected: %s", conn.RemoteAddr())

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
			log.Printf("Read error from %s: %v", conn.RemoteAddr(), err)
		}
		_ = conn.Close()
		return
	}
	username = strings.TrimSpace(username)

	err = h.RegisterWithUsername(username, conn)
	if err != nil {
		var msg string
		if errors.Is(err, hub.ErrUserRegistered) {
			login(h, username, conn, reader)
			return
		} else if errors.Is(err, hub.ErrUserLoggedIn) {
			msg = fmt.Sprintf("User with username %s already logged in now.\n", username)
		}

		_, err := conn.Write([]byte(msg))
		if err != nil {
			log.Printf("ERROR: Could not write to client: %v", err)
		}
		_ = conn.Close()
		return
	}

	chat(conn, username, h, reader)
}

func login(h *hub.Hub, username string, conn net.Conn, reader *bufio.Reader) {
	key := utils.Read("Enter key: ", conn, reader)
	if !h.Store.CanLogin(username, key) {
		return
	}

	chat(conn, username, h, reader)
}

func chat(conn net.Conn, username string, h *hub.Hub, reader *bufio.Reader) {
	_, err := conn.Write([]byte("Welcome! Type text and hit Enter.\n"))
	if err != nil {
		log.Printf("ERROR: Could not write to client: %v", err)
		return
	}

	for {
		message, err := reader.ReadString('\n')
		if err != nil {
			if !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
				log.Printf("Read error from %s: %v", conn.RemoteAddr(), err)
			}
			return
		}

		message = strings.TrimSpace(message)
		if len(message) == 0 {
			continue
		}

		response := fmt.Sprintf("[%s]: %s\n", username, message)
		h.Broadcast(username, response)
	}
}

func handleDisconnect(hub *hub.Hub, conn net.Conn) {
	if hub.ClientExists(conn) {
		hub.Disconnect(conn)
		return
	}

	utils.Disconnect(conn)
}
