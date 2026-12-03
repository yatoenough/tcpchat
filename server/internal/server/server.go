package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"github.com/yatoenough/tcpchat/server/internal/handler"
	"github.com/yatoenough/tcpchat/server/internal/hub"
	"github.com/yatoenough/tcpchat/server/internal/user"
)

const (
	shutdownTimeout = 5 * time.Second
	minAcceptDelay  = 5 * time.Millisecond
	maxAcceptDelay  = time.Second
)

var ErrAlreadyListening = errors.New("server is already listening")

type Server struct {
	addr    string
	handler func(net.Conn)
	hub     *hub.Hub

	mu       sync.Mutex
	listener net.Listener
	conns    map[net.Conn]struct{}
	wg       sync.WaitGroup

	ctx    context.Context
	cancel context.CancelFunc
}

func New(addr string) *Server {
	h := hub.NewHub(user.NewStore())

	ctx, cancel := context.WithCancel(context.Background())

	return &Server{
		addr:    addr,
		handler: handler.New(h),
		hub:     h,
		conns:   make(map[net.Conn]struct{}),
		ctx:     ctx,
		cancel:  cancel,
	}
}

func (s *Server) Listen() error {
	listener, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}

	s.mu.Lock()
	if s.listener != nil {
		s.mu.Unlock()
		_ = listener.Close()
		return ErrAlreadyListening
	}
	if s.ctx.Err() != nil {
		s.mu.Unlock()
		_ = listener.Close()
		return nil
	}
	s.listener = listener
	s.mu.Unlock()

	log.Printf("Listening on %s\n", listener.Addr())

	var delay time.Duration
	for {
		conn, err := listener.Accept()
		if err != nil {
			if s.ctx.Err() != nil {
				return nil
			}

			delay = max(minAcceptDelay, min(delay*2, maxAcceptDelay))
			log.Printf("accept connection: %v; retrying in %v", err, delay)

			select {
			case <-time.After(delay):
			case <-s.ctx.Done():
				return nil
			}
			continue
		}
		delay = 0

		if !s.trackConn(conn) {
			_ = conn.Close()
			continue
		}

		s.wg.Go(func() {
			defer s.untrackConn(conn)
			s.handler(conn)
		})
	}
}

// Addr returns the address the server is listening on, or nil if it is not listening.
func (s *Server) Addr() net.Addr {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.listener == nil {
		return nil
	}
	return s.listener.Addr()
}

func (s *Server) trackConn(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.ctx.Err() != nil {
		return false
	}
	s.conns[conn] = struct{}{}
	return true
}

func (s *Server) untrackConn(conn net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.conns, conn)
}

func (s *Server) Shutdown() error {
	s.cancel()

	s.mu.Lock()
	var err error
	if s.listener != nil {
		err = s.listener.Close()
	}
	// Close every accepted connection, including ones that have not
	// authenticated yet and are therefore unknown to the hub.
	for conn := range s.conns {
		_ = conn.Close()
	}
	s.mu.Unlock()

	s.hub.Close()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return err
	case <-time.After(shutdownTimeout):
		if err != nil {
			return fmt.Errorf("shutdown timed out: %w", err)
		}
		return errors.New("shutdown timed out")
	}
}
