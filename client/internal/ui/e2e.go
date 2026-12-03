package ui

import (
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/yatoenough/tcpchat/client/internal/e2e"
	"github.com/yatoenough/tcpchat/client/internal/keystore"
	"github.com/yatoenough/tcpchat/client/internal/protocol"
)

// trustCommand accepts a peer's changed key. It is handled by the client
// and never sent to the server.
const trustCommand = ":trust"

// trustHelp is shown in the server's :help output, aligned with its lines.
const trustHelp = "  " + trustCommand + " <name>  Trust a user's changed encryption key (client only)."

// peer is another online user who published an end-to-end key.
type peer struct {
	name string
	key  []byte
	// changed means the key differs from the one pinned earlier. Nothing is
	// encrypted for the peer until the user trusts the new key.
	changed bool
}

// e2eState is the end-to-end state of one chat session.
type e2eState struct {
	ready    bool
	identity e2e.Identity
	peers    map[string]*peer  // online peers, by lowercased name
	pins     map[string]string // trusted keys, by lowercased name
}

// startE2E loads or creates our identity once the chat is joined and
// publishes the public key.
func (m *Model) startE2E() {
	m.e2e = e2eState{peers: make(map[string]*peer), pins: make(map[string]string)}

	saved := false
	if m.keys != nil {
		if entry, ok := m.keys.Get(m.addr, m.username); ok {
			saved = true
			maps.Copy(m.e2e.pins, entry.Peers)
			if entry.Identity != "" {
				if id, err := e2e.Unmarshal(entry.Identity); err == nil {
					m.e2e.identity, m.e2e.ready = id, true
				} else {
					m.addLine(errorLine("Saved encryption key is unreadable; making a new one: " + err.Error()))
				}
			}
		}
	}

	if !m.e2e.ready {
		id, err := e2e.Generate()
		if err != nil {
			m.addLine(errorLine("Could not create an encryption key: " + err.Error() + ". Messages cannot be sent."))
			return
		}
		m.e2e.identity, m.e2e.ready = id, true

		switch {
		case !saved:
			m.addLine(errorLine("Encryption key not saved; others will see a new key next time you join."))
		default:
			if err := m.keys.PutIdentity(m.addr, m.username, id.Marshal()); err != nil {
				m.addLine(errorLine("Could not save the encryption key: " + err.Error()))
			}
		}
	}

	pub := m.e2e.identity.Public()
	if !m.send(protocol.PubkeyCommand + e2e.EncodePublic(pub)) {
		return
	}
	m.addLine(systemLine("End-to-end encryption on. Your fingerprint: " + e2e.Fingerprint(pub)))
}

// addPeer handles a published key, pinning it on first sight.
func (m *Model) addPeer(name string, key []byte) {
	id := strings.ToLower(name)
	enc := e2e.EncodePublic(key)
	p := &peer{name: name, key: key}

	switch pinned, ok := m.e2e.pins[id]; {
	case !ok:
		m.pin(name, enc)
		m.addLine(systemLine(fmt.Sprintf("%s's fingerprint: %s", name, e2e.Fingerprint(key))))
	case pinned != enc:
		p.changed = true
		if old, ok := m.e2e.peers[id]; !ok || !old.changed || string(old.key) != string(key) {
			m.addLine(errorLine(fmt.Sprintf(
				"%s's encryption key changed! New fingerprint: %s. Someone may be intercepting messages. "+
					"Nothing is encrypted for %s until you check the fingerprint with them and type %s %s.",
				name, e2e.Fingerprint(key), name, trustCommand, name)))
		}
	}
	m.e2e.peers[id] = p
}

func (m *Model) removePeer(name string) {
	delete(m.e2e.peers, strings.ToLower(name))
}

// trust accepts the current key of a peer whose key changed.
func (m *Model) trust(arg string) {
	p, ok := m.e2e.peers[strings.ToLower(strings.TrimSpace(arg))]
	switch {
	case arg == "":
		m.addLine(errorLine("Usage: " + trustCommand + " <name>"))
	case !ok:
		m.addLine(errorLine(arg + " is not online with encryption."))
	case !p.changed:
		m.addLine(systemLine(p.name + "'s key is already trusted."))
	default:
		p.changed = false
		m.pin(p.name, e2e.EncodePublic(p.key))
		m.addLine(systemLine(fmt.Sprintf("Trusted %s's new key (%s).", p.name, e2e.Fingerprint(p.key))))
	}
}

func (m *Model) pin(name, enc string) {
	m.e2e.pins[strings.ToLower(name)] = enc
	if m.keys == nil {
		return
	}
	if err := m.keys.PinPeer(m.addr, m.username, name, enc); err != nil && !errors.Is(err, keystore.ErrNoEntry) {
		m.addLine(errorLine("Could not save " + name + "'s key: " + err.Error()))
	}
}

// seal encrypts text for every trusted online peer.
func (m *Model) seal(text string) (string, error) {
	if !m.e2e.ready {
		return "", errors.New("encryption is unavailable")
	}
	recipients := make(map[string][]byte, len(m.e2e.peers))
	for _, p := range m.e2e.peers {
		if !p.changed {
			recipients[p.name] = p.key
		}
	}
	if len(recipients) == 0 {
		return "", errors.New("no one to send to: nobody else online has a trusted encryption key")
	}

	line, err := e2e.Seal(m.username, m.e2e.identity, text, recipients)
	if err != nil {
		return "", err
	}
	if len(line)+1 > protocol.MaxLineLength {
		return "", fmt.Errorf("message too long to encrypt for %d people", len(recipients))
	}
	return line, nil
}

// chatEvent renders a chat line, decrypting it if it is sealed.
func (m *Model) chatEvent(ev protocol.Chat) string {
	if !strings.HasPrefix(ev.Text, e2e.Prefix) {
		return chatLine(ev.From, plainTag+ev.Text)
	}

	p, ok := m.e2e.peers[strings.ToLower(ev.From)]
	if !ok || !m.e2e.ready {
		return errorLine("Could not decrypt a message from " + ev.From + ": no key for them.")
	}
	text, err := e2e.Open(ev.From, m.username, m.e2e.identity, p.key, ev.Text)
	switch {
	case errors.Is(err, e2e.ErrNotRecipient):
		return systemLine(ev.From + " sent a message that was not encrypted for you.")
	case err != nil:
		return errorLine("Could not decrypt a message from " + ev.From + ": " + err.Error() + ".")
	}

	// The server cannot sanitize what it cannot read, so do it here.
	text = protocol.Sanitize(text)
	if p.changed {
		return chatLine(ev.From, unverifiedTag+text)
	}
	return chatLine(ev.From, text)
}

// trusted counts the online peers that messages are encrypted for.
func (s e2eState) trusted() int {
	n := 0
	for _, p := range s.peers {
		if !p.changed {
			n++
		}
	}
	return n
}
