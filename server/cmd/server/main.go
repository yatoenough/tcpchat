package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/yatoenough/tcpchat/server/internal/server"
)

func main() {
	s := server.New(":6767")

	go func() {
		if err := s.Listen(); err != nil {
			log.Printf("Server stop error: %v\n", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	log.Println("Shutting down server...")

	if err := s.Shutdown(); err != nil {
		log.Printf("Error during shutdown: %v\n", err)
	}

	log.Println("Server stopped cleanly.")
}
