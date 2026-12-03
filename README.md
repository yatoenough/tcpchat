# tcpchat

A multi-client TCP chat server built with concurrent connection handling, message broadcasting, and thread-safe client management. Designed to demonstrate low-level network programming and socket management over raw TCP sockets. Uses goroutines for per-client socket reading/writing and synchronized channels for thread-safe message broadcasting. *Currently in early development stage, features and architecture may change*

![tcpchat client: two users chatting](example/chat.png)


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

3. Run the client (in another terminal)

```bash
cd client
go run ./cmd/client -user alice   # or: just run -user alice
```

Any line-based TCP tool works too, e.g. `nc localhost 6767`.

4. Run the tests

```bash
(cd server && go test -race ./...)   # or: just test, in each directory
(cd client && go test -race ./...)
```

## Client

A terminal UI built with [Bubble Tea](https://github.com/charmbracelet/bubbletea).

| Flag | Default | Description |
| --- | --- | --- |
| `-addr` | `localhost:6767` | Server address. |
| `-user` | | Username to fill in on the login screen. |
| `-keys` | `<config dir>/tcpchat/keys.json` | File where access keys are saved. |

When you register, the client saves your access key (per server and username)
in the key file, readable only by you. Next time you log in with that username
it sends the key automatically. If the server rejects the saved key, the
client asks for it and saves the key you enter. The config dir is
`~/Library/Application Support` on macOS, `~/.config` on Linux and
`%AppData%` on Windows.

| Key | Action |
| --- | --- |
| `Enter` | Connect / send message |
| `Tab` | Switch login field |
| `PgUp` / `PgDn`, mouse wheel | Scroll history |
| `Esc` | Back to login (while connecting or entering a key) |
| `Ctrl+C` | Quit |

Messages starting with `:` are sent to the server as commands.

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
- [x] Dedicated client application
- [ ] End-to-end encryption
- [ ] Server mesh topology & node auto-discovery
