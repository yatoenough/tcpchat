# tcpchat

A multi-client TCP chat server built with concurrent connection handling, message broadcasting, and thread-safe client management. Designed to demonstrate low-level network programming and socket management over raw TCP sockets. Uses goroutines for per-client socket reading/writing and synchronized channels for thread-safe message broadcasting. *Currently in early development stage, features and architecture may change*

![tcpchat client: two users chatting](example/chat.png)
![tcpchat: encryption showcase](example/e2e.png)

## Installation and running

1. Clone the repository:

```bash
git clone https://github.com/yatoenough/tcpchat.git
cd tcpchat
```

1. Run the server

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

1. Run the client (in another terminal)

```bash
cd client
go run ./cmd/client -user alice   # or: just run -user alice
```

Any line-based TCP tool can connect too, e.g. `nc localhost 6767`, but it
cannot read messages from the client: they are end-to-end encrypted (see
[Encryption](#encryption)), so it only shows `!e2e ...` lines.

1. Run the tests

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
in the key file, readable only by you, along with your encryption identity
and the keys of other users you have seen. Next time you log in with that username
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

Messages starting with `:` are sent to the server as commands, except
`:trust <name>`, which the client handles itself (see
[Encryption](#encryption)).

## Authentication

On first connect you pick a username (1-32 characters: letters, digits, `_`
or `-`; matched case-insensitively) and receive an access key. Reconnect with
the same username and enter that key to log in. Accounts are kept in memory
and are lost when the server restarts. Repeated failed logins from one IP are
temporarily blocked.

## Encryption

The client encrypts chat messages end to end, so the server only relays
ciphertext and cannot read or forge them.

- On first join the client creates an X25519 identity key, saves it in the
  key file next to your access key, and publishes the public half to the
  server. The server passes public keys between online users.
- Each message is encrypted once with a fresh key (AES-256-GCM). That key is
  then wrapped for every online user with a key derived from the X25519
  secret you share with them. Only you and that user can derive it, so a
  message that decrypts is guaranteed to come from who it says.
- Keys are pinned the first time you see them (trust on first use), and
  their fingerprints are shown in the chat. Compare fingerprints with the
  other person in some other way to rule out a server swapping keys. If
  someone's key later changes, the client warns you and encrypts nothing for
  them until you type `:trust <name>`.
- Raw TCP tools such as `nc` cannot decrypt, so their users cannot read
  messages sent from the client and see only `[name]: !e2e ...` lines. Their
  own messages are sent unencrypted and show up in the client tagged
  `[unencrypted]`.

Limitations: there is no forward secrecy (a stolen identity key exposes
past messages sent to it), messages only reach users who are online, and the
server still sees who talks to whom, when, and roughly how much.

## Commands

Commands begin with `:` and are handled by the server, except `:trust`,
which the client handles; they are not sent to other chat participants.

| Command | Description |
| --- | --- |
| `:help` | Display the available commands. |
| `:quit` | Disconnect from the chat. |
| `:pubkey <key>` | Publish your end-to-end encryption key. The client sends this for you. |
| `:trust <name>` | Trust a user's changed encryption key. Handled by the client, never sent to the server. |

## Roadmap

- [x] Core TCP chat functionality
- [x] Authentication
- [x] Command system (`:quit`, `:help`)
- [x] Dedicated client application
- [x] End-to-end encryption
- [ ] Server mesh topology & node auto-discovery
