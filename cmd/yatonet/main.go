package main

import (
	"github.com/yatoenough/yatonet/internal/handler"
	"github.com/yatoenough/yatonet/internal/server"
)

func main() {
	s := server.New(":6767", handler.New())
	s.Listen()
}
