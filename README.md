# tcpchat

A multi-client TCP chat server built with concurrent connection handling, message broadcasting, and thread-safe client management. Designed to demonstrate low-level network programming and socket management over raw TCP sockets. Uses goroutines for per-client socket reading/writing and synchronized channels for thread-safe message broadcasting. *Currently in early development stage, features and architecture may change*


## Installation and running

1. Clone the repository:

```bash
git clone https://github.com/yatoenough/tcpchat.git
cd tcpchat
```

2. Run the server

```bash
cd server
go run ./cmd/server
```

or using [justfile](https://github.com/casey/just) from the `server` directory

```bash
just run
```

The server listens on `:6767` by default; pass `-addr` to change it
(e.g. `go run ./cmd/server -addr 127.0.0.1:7000` or `just run -addr 127.0.0.1:7000`).
Until the dedicated client is ready, connect with any line-based TCP tool,
e.g. `nc localhost 6767`.

3. Run the tests

```bash
cd server
go test -race ./...   # or: just test
```

## Authentication

On first connect you pick a username (1-32 characters: letters, digits, `_`
or `-`; matched case-insensitively) and receive an access key. Reconnect with
the same username and enter that key to log in. Accounts are kept in memory
and are lost when the server restarts. Repeated failed logins from one IP are
temporarily blocked.

## Commands

Commands begin with `:` and are handled by the server; they are not sent to
other chat participants.

| Command | Description |
| --- | --- |
| `:help` | Display the available commands. |
| `:quit` | Disconnect from the chat. |

## Roadmap
- [x] Core TCP chat functionality
- [x] Authentication
- [x] Command system (`:quit`, `:help`)
- [ ] Dedicated client application
- [ ] End-to-end encryption
- [ ] Server mesh topology & node auto-discovery
