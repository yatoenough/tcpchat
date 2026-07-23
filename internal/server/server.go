package server

import (
	"log"
	"net"
)

type ConnHandler func(net.Conn)

type Server struct {
	Addr    string
	Handler ConnHandler
}

func New(addr string, handler ConnHandler) *Server {
	return &Server{
		Addr:    addr,
		Handler: handler,
	}
}

func (s *Server) Listen() {
	listener, err := net.Listen("tcp", s.Addr)
	if err != nil {
		log.Fatalf("ERROR: Could not bind to address %s\n: %v", s.Addr, err)
	}

	defer func() {
		_ = listener.Close()
	}()

	log.Printf("Listening on %s\n", s.Addr)

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("ERROR: Failed accepting connection: %v", err)
			continue
		}

		go s.Handler(conn)
	}
}
