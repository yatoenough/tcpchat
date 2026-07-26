# tcpchat

A multi-client TCP chat server built with concurrent connection handling, message broadcasting, and thread-safe client management. Designed to demonstrate low-level network programming and socket management over raw TCP sockets. Uses goroutines for per-client socket reading/writing and synchronized channels for thread-safe message broadcasting. *Currently in early development stage, features and architecture may change*


## Installation and running

1. Clone the repository:

```bash
git clone https://github.com/yatoenough/tcpchat.git
cd tcp-chat-server
```

2. Run the server

```bash
go run cmd/tcpchat/main.go
```

or using [justfile](https://github.com/casey/just)

```bash
just run
```

## Roadmap
- [x] Core TCP chat functionality
- [ ] Authentication & moderation features
- [ ] Slash command system (`/quit`, `/ban`, etc.)
- [ ] Dedicated client application
- [ ] End-to-end encryption
- [ ] Server mesh topology & node auto-discovery
