// Package ui is the Bubble Tea interface of the tcpchat client.
package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/yatoenough/tcpchat/client/internal/conn"
	"github.com/yatoenough/tcpchat/client/internal/keystore"
	"github.com/yatoenough/tcpchat/client/internal/protocol"
)

const (
	connectTimeout = 10 * time.Second
	// maxMessageLength keeps encrypted messages for dozens of recipients
	// under the server's line limit, even when every character takes
	// several bytes.
	maxMessageLength = 1000
	maxHistory       = 2000
)

type state int

const (
	stateLogin state = iota
	stateConnecting
	stateKeyEntry
	stateChat
	stateEnded
)

// Messages produced by commands.
type (
	connectedMsg struct {
		attempt int
		conn    *conn.Conn
	}
	connectErrMsg struct {
		attempt int
		err     error
	}
	eventMsg struct {
		conn  *conn.Conn
		event protocol.Event
	}
)

// Options configure a new Model.
type Options struct {
	Addr     string
	Username string
	// Keys stores access keys; nil disables saving them.
	Keys *keystore.Store
	// KeysErr explains why Keys is nil, if it is.
	KeysErr error
	// Dial connects to a server; nil uses conn.Dial.
	Dial func(ctx context.Context, addr string) (*conn.Conn, error)
}

type Model struct {
	state         state
	width, height int

	addrInput textinput.Model
	userInput textinput.Model
	keyInput  textinput.Model
	msgInput  textinput.Model
	history   viewport.Model
	lines     []string // history as added
	wrapped   []string // lines word-wrapped to the current width

	keys    *keystore.Store
	keysErr error
	dial    func(ctx context.Context, addr string) (*conn.Conn, error)

	conn         *conn.Conn
	attempt      int // identifies the current dial, to ignore stale results
	addr         string
	username     string
	usedSavedKey bool
	skipSavedKey bool   // the saved key was rejected; ask for it instead
	typedKey     string // key entered by hand, saved once it works
	saidGoodbye  bool
	e2e          e2eState

	loginErr string
	endedErr string
}

func New(opts Options) Model {
	newInput := func(placeholder string) textinput.Model {
		in := textinput.New()
		in.Prompt = ""
		in.Placeholder = placeholder
		in.SetWidth(30)
		return in
	}

	addr := newInput("localhost:6767")
	addr.SetValue(opts.Addr)
	addr.CharLimit = 255

	user := newInput("username")
	user.SetValue(opts.Username)
	user.CharLimit = 32

	key := newInput("access key")
	key.EchoMode = textinput.EchoPassword
	key.CharLimit = 128

	msg := textinput.New()
	msg.Prompt = "> "
	msg.Placeholder = "Type a message or :help"
	msg.CharLimit = maxMessageLength

	history := viewport.New()

	dial := opts.Dial
	if dial == nil {
		dial = conn.Dial
	}

	m := Model{
		state:     stateLogin,
		width:     80,
		height:    24,
		addrInput: addr,
		userInput: user,
		keyInput:  key,
		msgInput:  msg,
		history:   history,
		keys:      opts.Keys,
		keysErr:   opts.KeysErr,
		dial:      dial,
	}
	if opts.Addr != "" && opts.Username == "" {
		m.userInput.Focus()
	} else {
		m.addrInput.Focus()
	}
	m.resize()
	return m
}

func (m Model) Init() tea.Cmd {
	return textinput.Blink
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		return m, nil

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.closeConn()
			return m, tea.Quit
		}

	case tea.MouseWheelMsg:
		var cmd tea.Cmd
		m.history, cmd = m.history.Update(msg)
		return m, cmd

	case connectedMsg:
		if msg.attempt != m.attempt || m.state != stateConnecting || m.conn != nil {
			_ = msg.conn.Close()
			return m, nil
		}
		m.conn = msg.conn
		return m, waitForEvent(m.conn)

	case connectErrMsg:
		if msg.attempt == m.attempt && m.state == stateConnecting && m.conn == nil {
			m.backToLogin("Could not connect: " + msg.err.Error())
		}
		return m, nil

	case eventMsg:
		if msg.conn != m.conn || m.conn == nil {
			return m, nil // left over from an earlier connection
		}
		return m.handleEvent(msg.event)
	}

	switch m.state {
	case stateLogin:
		return m.updateLogin(msg)
	case stateConnecting:
		return m.updateConnecting(msg)
	case stateKeyEntry:
		return m.updateKeyEntry(msg)
	case stateChat:
		return m.updateChat(msg)
	case stateEnded:
		return m.updateEnded(msg)
	}
	return m, nil
}

func (m Model) updateLogin(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "tab", "shift+tab", "up", "down":
			if m.addrInput.Focused() {
				m.addrInput.Blur()
				return m, m.userInput.Focus()
			}
			m.userInput.Blur()
			return m, m.addrInput.Focus()

		case "enter":
			addr := strings.TrimSpace(m.addrInput.Value())
			if addr == "" {
				addr = m.addrInput.Placeholder
			}
			user := strings.TrimSpace(m.userInput.Value())
			if user == "" {
				m.loginErr = "Enter a username."
				return m, nil
			}
			if user != m.username || addr != m.addr {
				m.skipSavedKey = false
			}
			m.addr, m.username = addr, user
			m.loginErr = ""
			m.usedSavedKey = false
			m.typedKey = ""
			m.state = stateConnecting
			m.attempt++
			return m, m.dialCmd(m.attempt, addr)
		}
	}

	var cmd tea.Cmd
	if m.addrInput.Focused() {
		m.addrInput, cmd = m.addrInput.Update(msg)
	} else {
		m.userInput, cmd = m.userInput.Update(msg)
	}
	return m, cmd
}

func (m Model) updateConnecting(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "esc" {
		m.backToLogin("")
	}
	return m, nil
}

func (m Model) updateKeyEntry(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			m.backToLogin("")
			return m, nil
		case "enter":
			k := strings.TrimSpace(m.keyInput.Value())
			if k == "" {
				return m, nil
			}
			m.keyInput.Reset()
			m.keyInput.Blur()
			m.state = stateConnecting
			m.typedKey = k
			m.send(k)
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.keyInput, cmd = m.keyInput.Update(msg)
	return m, cmd
}

func (m Model) updateChat(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "pgup":
			m.history.PageUp()
			return m, nil
		case "pgdown":
			m.history.PageDown()
			return m, nil
		case "enter":
			text := strings.TrimSpace(m.msgInput.Value())
			if text == "" {
				return m, nil
			}
			m.msgInput.Reset()
			if arg, ok := strings.CutPrefix(text, trustCommand); ok && (arg == "" || arg[0] == ' ') {
				m.trust(strings.TrimSpace(arg))
				return m, nil
			}
			if strings.HasPrefix(text, ":") {
				m.send(text)
				return m, nil
			}

			line, err := m.seal(text)
			if err != nil {
				m.addLine(errorLine("Not sent: " + err.Error() + "."))
				m.msgInput.SetValue(text)
				return m, nil
			}
			if m.send(line) {
				// The server does not echo our own messages back.
				m.addLine(chatLine(m.username, protocol.Sanitize(text)))
			}
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.msgInput, cmd = m.msgInput.Update(msg)
	return m, cmd
}

func (m Model) updateEnded(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "enter", "q", "esc":
			return m, tea.Quit
		case "pgup":
			m.history.PageUp()
		case "pgdown":
			m.history.PageDown()
		}
	}
	return m, nil
}

func (m Model) handleEvent(ev protocol.Event) (tea.Model, tea.Cmd) {
	next := waitForEvent(m.conn)

	switch ev := ev.(type) {
	case protocol.PromptUsername:
		m.send(m.username)

	case protocol.PromptKey:
		if m.keys != nil && !m.skipSavedKey {
			if entry, ok := m.keys.Get(m.addr, m.username); ok {
				m.usedSavedKey = true
				m.send(entry.Key)
				return m, next
			}
		}
		m.state = stateKeyEntry
		return m, tea.Batch(next, m.keyInput.Focus())

	case protocol.Registered:
		m.addLine(systemLine(fmt.Sprintf("Registered as %s. Your access key: %s", m.username, ev.Key)))
		if m.keys == nil {
			reason := "key storage is unavailable"
			if m.keysErr != nil {
				reason = m.keysErr.Error()
			}
			m.addLine(errorLine("Could not save the key (" + reason + "). Write it down."))
		} else if err := m.keys.Put(m.addr, m.username, ev.Key); err != nil {
			m.addLine(errorLine("Could not save the key: " + err.Error() + ". Write it down."))
		} else {
			m.addLine(systemLine("Key saved to " + m.keys.Path()))
		}

	case protocol.Joined:
		m.state = stateChat
		m.skipSavedKey = false
		if m.usedSavedKey {
			// Use the name as it was registered, which is how others see it.
			if entry, ok := m.keys.Get(m.addr, m.username); ok {
				m.username = entry.Name
			}
		}
		m.addLine(systemLine(fmt.Sprintf("Joined %s as %s. Type :help for commands.", m.addr, m.username)))
		if m.typedKey != "" && m.keys != nil {
			if err := m.keys.Put(m.addr, m.username, m.typedKey); err != nil {
				m.addLine(errorLine("Could not save the key: " + err.Error()))
			} else {
				m.addLine(systemLine("Key saved to " + m.keys.Path()))
			}
		}
		m.typedKey = ""
		m.startE2E()
		if m.conn == nil {
			return m, nil // sending the key failed
		}
		return m, tea.Batch(next, m.msgInput.Focus())

	case protocol.ServerError:
		if m.state == stateChat {
			m.addLine(errorLine(ev.Text))
			return m, next
		}
		text := ev.Text
		if m.usedSavedKey && strings.HasPrefix(text, "Login failed") {
			text += " The saved key was rejected; enter it manually."
			m.skipSavedKey = true
		}
		m.backToLogin(text)
		return m, nil

	case protocol.Chat:
		m.addLine(m.chatEvent(ev))

	case protocol.PeerKey:
		m.addPeer(ev.Name, ev.Key)

	case protocol.PeerLeft:
		m.removePeer(ev.Name)

	case protocol.System:
		if ev.Text == protocol.GoodbyeLine {
			m.saidGoodbye = true
		}
		m.addLine(systemLine(ev.Text))
		if ev.Text == protocol.HelpHeader && m.state == stateChat {
			// List the commands the client handles itself with the server's.
			m.addLine(systemLine(trustHelp))
		}

	case protocol.Disconnected:
		return m.handleDisconnect(ev.Err)
	}

	return m, next
}

func (m Model) handleDisconnect(err error) (tea.Model, tea.Cmd) {
	m.closeConn()

	switch m.state {
	case stateChat:
		if m.saidGoodbye {
			return m, tea.Quit
		}
		m.state = stateEnded
		m.msgInput.Blur()
		m.endedErr = "Disconnected by server"
		if err != nil {
			m.endedErr = "Disconnected: " + err.Error()
		}
		m.addLine(errorLine(m.endedErr + ". Press Enter to quit."))
	default:
		reason := "Connection closed by server."
		if err != nil {
			reason = "Connection lost: " + err.Error()
		}
		m.backToLogin(reason)
	}
	return m, nil
}

// send writes a line to the server. On failure it ends the session and
// reports false.
func (m *Model) send(line string) bool {
	if m.conn == nil {
		return false
	}
	if err := m.conn.Send(line); err != nil {
		if m.state == stateChat {
			m.closeConn()
			m.state = stateEnded
			m.endedErr = "Send failed: " + err.Error()
			m.addLine(errorLine(m.endedErr + ". Press Enter to quit."))
		} else {
			m.backToLogin("Send failed: " + err.Error())
		}
		return false
	}
	return true
}

func (m *Model) backToLogin(errText string) {
	m.closeConn()
	m.state = stateLogin
	m.loginErr = errText
	m.keyInput.Reset()
	m.keyInput.Blur()
}

func (m *Model) closeConn() {
	if m.conn != nil {
		_ = m.conn.Close()
		m.conn = nil
	}
}

func (m *Model) addLine(line string) {
	follow := m.history.AtBottom()

	m.lines = append(m.lines, line)
	m.wrapped = append(m.wrapped, m.wrap(line))
	if len(m.lines) > maxHistory {
		m.lines = m.lines[len(m.lines)-maxHistory:]
		m.wrapped = m.wrapped[len(m.wrapped)-maxHistory:]
	}
	m.history.SetContent(strings.Join(m.wrapped, "\n"))

	if follow {
		m.history.GotoBottom()
	}
}

// resize lays out the chat screen: history, input line, status bar.
func (m *Model) resize() {
	m.history.SetWidth(m.width)
	m.history.SetHeight(max(1, m.height-2))
	m.msgInput.SetWidth(max(10, m.width-3))

	m.wrapped = m.wrapped[:0]
	for _, line := range m.lines {
		m.wrapped = append(m.wrapped, m.wrap(line))
	}
	m.history.SetContent(strings.Join(m.wrapped, "\n"))
	m.history.GotoBottom()
}

// wrap word-wraps a history line to the window width.
func (m *Model) wrap(line string) string {
	return lipgloss.NewStyle().Width(max(1, m.width)).Render(line)
}

func (m Model) dialCmd(attempt int, addr string) tea.Cmd {
	dial := m.dial
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
		defer cancel()

		c, err := dial(ctx, addr)
		if err != nil {
			return connectErrMsg{attempt: attempt, err: err}
		}
		return connectedMsg{attempt: attempt, conn: c}
	}
}

// waitForEvent delivers the next server event as a message.
func waitForEvent(c *conn.Conn) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-c.Events()
		if !ok {
			return nil
		}
		return eventMsg{conn: c, event: ev}
	}
}
