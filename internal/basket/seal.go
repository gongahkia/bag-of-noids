package basket

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"

	"github.com/gongahkia/bag-of-noids/internal/keychain"
)

var errTooLong = errors.New("the message is too long to send")

const (
	maxEnvelope = 23 << 10 // relays take events up to 32 KiB, after base64
	sealInfo    = "bag-of-noids basket seal v1"
	signContext = "bag-of-noids basket message v1\x00"
	keyName     = "basket-identity-v1"
)

var errUnreadable = errors.New("this message was not made for this bag, or was changed on the way")

// Keys are a bag's public half: Sign proves who wrote a message, messages to
// this bag are locked with Box, and Post is where they are left.
type Keys struct {
	Sign []byte `json:"sign"`
	Box  []byte `json:"box"`
	Post []byte `json:"post"`
}

func (k Keys) valid() bool {
	return len(k.Sign) == ed25519.PublicKeySize && len(k.Box) == 32 && len(k.Post) == 32
}

// Mailbox is the address letters to this bag are left at.
func (k Keys) Mailbox() string { return hex.EncodeToString(k.Post) }

// Address names a bag: a digest of all its keys, so none can be swapped.
func (k Keys) Address() string {
	sum := sha256.Sum256(slices.Concat([]byte("basket address\x00"), k.Sign, k.Box, k.Post))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type identity struct {
	sign ed25519.PrivateKey
	box  *ecdh.PrivateKey
	post *btcec.PrivateKey
	// context is part of every signature, so a letter between friends can
	// never be read as one between a person's own laptops, or the reverse.
	context string
}

func (i identity) keys() Keys {
	return Keys{Sign: i.sign.Public().(ed25519.PublicKey), Box: i.box.PublicKey().Bytes(), Post: schnorr.SerializePubKey(i.post.PubKey())}
}

// loadIdentity reads this bag's keys, making them the first time. The caller
// holds the basket lock, so two processes cannot each make a different one.
func loadIdentity(secrets keychain.Backend) (identity, error) {
	return loadIdentityAs(secrets, keyName, signContext)
}

func loadIdentityAs(secrets keychain.Backend, keyName, context string) (identity, error) {
	if secrets == nil {
		return identity{}, errors.New("a basket needs a place to keep its keys, and this computer has none")
	}
	saved, found, err := secrets.Get(keyName)
	if err != nil {
		return identity{}, err
	}
	seed := make([]byte, 96)
	if found {
		if seed, err = base64.StdEncoding.DecodeString(saved); err != nil || len(seed) != 96 {
			return identity{}, errors.New("this bag's saved keys are damaged")
		}
	} else {
		if _, err := rand.Read(seed); err != nil {
			return identity{}, err
		}
		if err := secrets.Set(keyName, base64.StdEncoding.EncodeToString(seed)); err != nil {
			return identity{}, err
		}
	}
	box, err := ecdh.X25519().NewPrivateKey(seed[32:64])
	if err != nil {
		return identity{}, err
	}
	post, _ := btcec.PrivKeyFromBytes(seed[64:])
	return identity{sign: ed25519.NewKeyFromSeed(seed[:32]), box: box, post: post, context: context}, nil
}

// message is what the two bags see. Everything in it is signed, including who
// it is for, so a friend cannot pass it on as if it were meant for another bag.
type message struct {
	ID   string    `json:"id"`
	From Keys      `json:"from"`
	To   string    `json:"to"`
	Kind string    `json:"kind"`
	Sent time.Time `json:"sent"`

	Secret  string    `json:"secret,omitempty"`
	Name    string    `json:"name,omitempty"`
	Ask     string    `json:"ask,omitempty"`
	Request *Request  `json:"request,omitempty"`
	Reply   *Response `json:"reply,omitempty"`
	Errand  *errand   `json:"errand,omitempty"` // between a person's own laptops
}

type signed struct {
	Body      []byte `json:"body"`
	Signature []byte `json:"signature"`
}

// envelope is all that a relay sees: a one-time key and locked bytes.
type envelope struct {
	Version int    `json:"v"`
	Key     []byte `json:"key"`
	Data    []byte `json:"data"`
}

func sealKey(shared, once, recipient []byte) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, shared, append(append([]byte{}, once...), recipient...), sealInfo, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (i identity) seal(to Keys, m message) ([]byte, error) {
	if !to.valid() {
		return nil, errors.New("the other bag's keys are not valid")
	}
	m.From, m.To = i.keys(), to.Address()
	body, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	plain, err := json.Marshal(signed{Body: body, Signature: ed25519.Sign(i.sign, append([]byte(i.context), body...))})
	if err != nil {
		return nil, err
	}
	recipient, err := ecdh.X25519().NewPublicKey(to.Box)
	if err != nil {
		return nil, err
	}
	once, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	shared, err := once.ECDH(recipient)
	if err != nil {
		return nil, err
	}
	aead, err := sealKey(shared, once.PublicKey().Bytes(), to.Box)
	if err != nil {
		return nil, err
	}
	// The key is used for exactly one message, so a fixed nonce is safe.
	data := aead.Seal(nil, make([]byte, aead.NonceSize()), plain, []byte(sealInfo))
	raw, err := json.Marshal(envelope{Version: 1, Key: once.PublicKey().Bytes(), Data: data})
	if err == nil && len(raw) > maxEnvelope {
		return nil, errTooLong
	}
	return raw, err
}

func (i identity) open(raw []byte) (message, error) {
	var sealed envelope
	if len(raw) > maxEnvelope || json.Unmarshal(raw, &sealed) != nil || sealed.Version != 1 {
		return message{}, errUnreadable
	}
	once, err := ecdh.X25519().NewPublicKey(sealed.Key)
	if err != nil {
		return message{}, errUnreadable
	}
	shared, err := i.box.ECDH(once)
	if err != nil {
		return message{}, errUnreadable
	}
	aead, err := sealKey(shared, sealed.Key, i.keys().Box)
	if err != nil {
		return message{}, errUnreadable
	}
	plain, err := aead.Open(nil, make([]byte, aead.NonceSize()), sealed.Data, []byte(sealInfo))
	if err != nil {
		return message{}, errUnreadable
	}
	var outer signed
	var m message
	if json.Unmarshal(plain, &outer) != nil || json.Unmarshal(outer.Body, &m) != nil || !m.From.valid() ||
		!ed25519.Verify(m.From.Sign, append([]byte(i.context), outer.Body...), outer.Signature) ||
		m.To != i.keys().Address() || m.ID == "" || len(m.ID) > 64 {
		return message{}, errUnreadable
	}
	return m, nil
}
