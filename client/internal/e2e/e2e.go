// Package e2e encrypts chat messages end to end.
//
// Every user has a long-term X25519 identity key. A message is encrypted
// once with a random single-use key K (AES-256-GCM), and K is then wrapped
// for each recipient with a key derived from the static X25519 secret
// between sender and recipient. Only the sender and that recipient can
// derive the wrapping key, so a successful unwrap proves who sent the
// message. Each wrap also authenticates a hash of the body, so a recipient
// cannot reuse K to pass off a different body to someone else.
//
// A sealed message is one line:
//
//	!e2e 1 <nonce> <ciphertext> <name>=<wrap> <name>=<wrap> ...
//
// with every binary field in unpadded base64url. There is no forward
// secrecy: anyone who later steals a private key can read the messages
// that key could read.
package e2e

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// Prefix starts every sealed message.
const Prefix = "!e2e "

const (
	version = "1"
	// PublicKeySize is the length of an X25519 public key in bytes.
	PublicKeySize = 32
	keySize       = 32
	nonceSize     = 12
	hkdfInfo      = "tcpchat-e2e-v1|"
)

var (
	ErrMalformed    = errors.New("malformed encrypted message")
	ErrNotRecipient = errors.New("message was not encrypted for you")
	ErrDecrypt      = errors.New("message failed authentication")
	ErrNoRecipients = errors.New("no recipients")
)

var b64 = base64.RawURLEncoding

// Identity is a user's long-term X25519 key pair.
type Identity struct {
	priv *ecdh.PrivateKey
}

// Generate creates a new random identity.
func Generate() (Identity, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return Identity{}, err
	}
	return Identity{priv: priv}, nil
}

// Unmarshal restores an identity saved with Marshal.
func Unmarshal(s string) (Identity, error) {
	raw, err := b64.DecodeString(s)
	if err != nil {
		return Identity{}, fmt.Errorf("decode identity: %w", err)
	}
	priv, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return Identity{}, fmt.Errorf("decode identity: %w", err)
	}
	return Identity{priv: priv}, nil
}

// Marshal encodes the private key for storage. Keep the result secret.
func (id Identity) Marshal() string {
	return b64.EncodeToString(id.priv.Bytes())
}

// Public returns the public key.
func (id Identity) Public() []byte {
	return id.priv.PublicKey().Bytes()
}

// EncodePublic encodes a public key for the wire.
func EncodePublic(pub []byte) string {
	return b64.EncodeToString(pub)
}

// DecodePublic parses a public key from the wire.
func DecodePublic(s string) ([]byte, error) {
	pub, err := b64.DecodeString(s)
	if err != nil || len(pub) != PublicKeySize {
		return nil, errors.New("invalid public key")
	}
	return pub, nil
}

// Fingerprint is a short, human-comparable digest of a public key.
func Fingerprint(pub []byte) string {
	sum := sha256.Sum256(pub)
	h := hex.EncodeToString(sum[:16])
	groups := make([]string, 0, len(h)/4)
	for i := 0; i < len(h); i += 4 {
		groups = append(groups, h[i:i+4])
	}
	return strings.Join(groups, " ")
}

// Seal encrypts plaintext from sender for every peer (name to public key)
// and returns the line to send.
func Seal(sender string, id Identity, plaintext string, peers map[string][]byte) (string, error) {
	if len(peers) == 0 {
		return "", ErrNoRecipients
	}

	key := make([]byte, keySize)
	rand.Read(key)
	nonce := make([]byte, nonceSize)
	rand.Read(nonce)

	body, err := newGCM(key)
	if err != nil {
		return "", err
	}
	ct := body.Seal(nil, nonce, []byte(plaintext), nil)
	aad := bodyHash(nonce, ct)

	var b strings.Builder
	b.WriteString(Prefix + version + " " + b64.EncodeToString(nonce) + " " + b64.EncodeToString(ct))
	for name, pub := range peers {
		wk, err := wrapKey(id, pub, sender, name)
		if err != nil {
			return "", fmt.Errorf("wrap for %s: %w", name, err)
		}
		aead, err := newGCM(wk)
		if err != nil {
			return "", err
		}
		wrapNonce := make([]byte, nonceSize)
		rand.Read(wrapNonce)
		wrap := aead.Seal(wrapNonce, wrapNonce, key, aad)
		b.WriteString(" " + name + "=" + b64.EncodeToString(wrap))
	}
	return b.String(), nil
}

// Open decrypts a line that sender sealed for me. senderPub is the
// sender's public key as the caller knows it.
func Open(sender, me string, id Identity, senderPub []byte, line string) (string, error) {
	rest, ok := strings.CutPrefix(line, Prefix)
	if !ok {
		return "", ErrMalformed
	}
	fields := strings.Fields(rest)
	if len(fields) < 4 || fields[0] != version {
		return "", ErrMalformed
	}
	nonce, err := b64.DecodeString(fields[1])
	if err != nil || len(nonce) != nonceSize {
		return "", ErrMalformed
	}
	ct, err := b64.DecodeString(fields[2])
	if err != nil {
		return "", ErrMalformed
	}

	var wrap []byte
	for _, f := range fields[3:] {
		name, enc, ok := strings.Cut(f, "=")
		if !ok {
			return "", ErrMalformed
		}
		if strings.EqualFold(name, me) {
			if wrap, err = b64.DecodeString(enc); err != nil || len(wrap) < nonceSize {
				return "", ErrMalformed
			}
			break
		}
	}
	if wrap == nil {
		return "", ErrNotRecipient
	}

	wk, err := wrapKey(id, senderPub, sender, me)
	if err != nil {
		return "", ErrDecrypt
	}
	aead, err := newGCM(wk)
	if err != nil {
		return "", err
	}
	key, err := aead.Open(nil, wrap[:nonceSize], wrap[nonceSize:], bodyHash(nonce, ct))
	if err != nil || len(key) != keySize {
		return "", ErrDecrypt
	}

	body, err := newGCM(key)
	if err != nil {
		return "", err
	}
	pt, err := body.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", ErrDecrypt
	}
	return string(pt), nil
}

// wrapKey derives the key that wraps message keys from sender to recipient.
// Both sides derive the same key: X25519 is symmetric, and the info string
// always puts the sender first.
func wrapKey(id Identity, peerPub []byte, sender, recipient string) ([]byte, error) {
	pub, err := ecdh.X25519().NewPublicKey(peerPub)
	if err != nil {
		return nil, err
	}
	shared, err := id.priv.ECDH(pub)
	if err != nil {
		return nil, err
	}
	info := hkdfInfo + strings.ToLower(sender) + "|" + strings.ToLower(recipient)
	return hkdf.Key(sha256.New, shared, nil, info, keySize)
}

func bodyHash(nonce, ct []byte) []byte {
	h := sha256.New()
	h.Write([]byte(version))
	h.Write(nonce)
	h.Write(ct)
	return h.Sum(nil)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
