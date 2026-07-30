package server

import (
	"context"
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"github.com/yatoenough/tcpchat/internal/handler"
	"github.com/yatoenough/tcpchat/internal/hub"
	"github.com/yatoenough/tcpchat/internal/user"
)

type Server struct {
	Addr    string
	Handler func(net.Conn)
	hub     *hub.Hub

	listener net.Listener
	mu       sync.Mutex
	wg       sync.WaitGroup

	ctx    context.Context
	cancel context.CancelFunc
}

func New(addr string) *Server {
	h := hub.NewHub(user.NewStore())
	handlerFunc := handler.New(h)

	ctx, cancel := context.WithCancel(context.Background())

	return &Server{
		Addr:    addr,
		Handler: handlerFunc,
		hub:     h,
		ctx:     ctx,
		cancel:  cancel,
	}
}

func (s *Server) Listen() error {
	listener, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.listener = listener
	s.mu.Unlock()

	log.Printf("Listening on %s\n", s.Addr)

	for {
		conn, err := listener.Accept()
		if err != nil {
			select {
			case <-s.ctx.Done():
				return nil
			default:
				log.Printf("ERROR: Failed accepting connection: %v\n", err)
				continue
			}
		}

		s.wg.Go(func() {
			s.Handler(conn)
		})
	}
}

func (s *Server) Shutdown() error {
	s.cancel()

	s.mu.Lock()
	var err error
	if s.listener != nil {
		err = s.listener.Close()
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
	case <-time.After(5 * time.Second):
		return fmt.Errorf("shutdown timed out: %w", err)
	}
}
