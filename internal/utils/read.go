package utils

import (
	"bufio"
	"errors"
	"io"
	"log"
	"net"
	"strings"
)

func Read(prompt string, conn net.Conn, reader *bufio.Reader) string {
	_, err := conn.Write([]byte(prompt))
	if err != nil {
		log.Printf("ERROR: Could not write to client: %v", err)
		_ = conn.Close()
		return ""
	}

	input, err := reader.ReadString('\n')
	if err != nil {
		if !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
			log.Printf("Read error from %s: %v", conn.RemoteAddr(), err)
		}
		_ = conn.Close()
		return ""
	}
	return strings.TrimSpace(input)
}
