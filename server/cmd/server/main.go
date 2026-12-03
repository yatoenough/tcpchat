package main

import (
	"flag"
	"log/slog"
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
			slog.Error("server error", "err", err)
			os.Exit(1)
		}
		return
	case <-stop:
	}

	slog.Info("shutting down server")

	if err := s.Shutdown(); err != nil {
		slog.Error("shutdown failed", "err", err)
		os.Exit(1)
	}

	slog.Info("server stopped cleanly")
}
