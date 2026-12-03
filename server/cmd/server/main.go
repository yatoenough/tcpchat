package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/yatoenough/tcpchat/server/internal/server"
)

func main() {
	addr := flag.String("addr", ":6767", "TCP address to listen on")
	flag.Parse()

	s := server.New(*addr)

	errCh := make(chan error, 1)
	go func() {
		errCh <- s.Listen()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil {
			log.Fatalf("Server error: %v", err)
		}
		return
	case <-stop:
	}

	log.Println("Shutting down server...")

	if err := s.Shutdown(); err != nil {
		log.Printf("Error during shutdown: %v\n", err)
	}

	log.Println("Server stopped cleanly.")
}
