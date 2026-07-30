package handler

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strings"

	"github.com/yatoenough/tcpchat/server/internal/command"
	"github.com/yatoenough/tcpchat/server/internal/hub"
)

const (
	usernamePrompt = "Welcome! Enter your username.\n"
	keyPrompt      = "Enter key: "
	chatPrompt     = "Welcome! Type text and hit Enter.\n"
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
	if err := write(conn, usernamePrompt); err != nil {
		return
	}

	username, err := readLine(conn, reader)
	if err != nil {
		return
	}

	key, err := h.Register(username, conn)
	if err != nil {
		switch {
		case errors.Is(err, hub.ErrUserRegistered):
			login(h, username, conn, reader)
			return
		case errors.Is(err, hub.ErrUserLoggedIn):
			_ = write(conn, fmt.Sprintf("User %q is already logged in.\n", username))
		case errors.Is(err, hub.ErrInvalidUsername):
			_ = write(conn, "Username cannot be empty.\n")
		default:
			log.Printf("registration failed for %q: %v", username, err)
			_ = write(conn, "Registration failed.\n")
		}
		return
	}

	if err := write(conn, fmt.Sprintf("Registered. Your access key: %s\n", key)); err != nil {
		return
	}
	chat(conn, username, h, reader)
}

func login(h *hub.Hub, username string, conn net.Conn, reader *bufio.Reader) {
	if err := write(conn, keyPrompt); err != nil {
		return
	}

	key, err := readLine(conn, reader)
	if err != nil {
		return
	}
	if err := h.Login(username, key, conn); err != nil {
		if errors.Is(err, hub.ErrUserLoggedIn) {
			_ = write(conn, fmt.Sprintf("User %q is already logged in.\n", username))
		} else {
			_ = write(conn, "Login failed.\n")
		}
		return
	}

	chat(conn, username, h, reader)
}

func chat(conn net.Conn, username string, h *hub.Hub, reader *bufio.Reader) {
	if err := write(conn, chatPrompt); err != nil {
		return
	}

	for {
		message, err := readLine(conn, reader)
		if err != nil {
			return
		}

		if message == "" {
			continue
		}

		if result := command.Parse(message); result.Handled {
			if result.Response != "" {
				if err := write(conn, result.Response); err != nil {
					return
				}
			}
			if result.Quit {
				return
			}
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

	if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		log.Printf("close connection to %s: %v", conn.RemoteAddr(), err)
	}
}

func readLine(conn net.Conn, reader *bufio.Reader) (string, error) {
	input, err := reader.ReadString('\n')
	if err != nil {
		if !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
			log.Printf("read from %s: %v", conn.RemoteAddr(), err)
		}
		return "", err
	}

	return strings.TrimSpace(input), nil
}

func write(conn net.Conn, message string) error {
	if _, err := io.WriteString(conn, message); err != nil {
		log.Printf("write to %s: %v", conn.RemoteAddr(), err)
		return err
	}
	return nil
}
