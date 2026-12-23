package basket

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/coder/websocket"
)

// PublicRelays are free Nostr relays run by other people. They keep a letter
// until the other laptop wakes up, so nobody has to host anything. Letters go
// to all of them, because any one may be down, full or drop old events.
var PublicRelays = []string{"wss://relay.damus.io", "wss://nos.lol", "wss://relay.primal.net", "wss://nostr.mom"}

const (
	letterKind  = 1059 // NIP-59 gift wrap: relays keep these for one reader
	signInKind  = 22242
	relayWait   = 12 * time.Second
	maxLetters  = 500
	maxRelayMsg = 256 << 10
)

// Nostr is a Mailbox on public relays. Each letter is signed with a key used
// once, so a relay cannot tell who wrote it. It does see who it is for.
type Nostr struct {
	relays []string
	key    *btcec.PrivateKey // proves to a relay that this bun may read its letters

	mu   sync.Mutex
	done map[string]time.Time
}

// Nostr opens this bun's mailbox on relays, or on the public ones if none are
// given. Only wss:// is allowed, or ws:// to this computer for tests.
func (b *Basket) Nostr(relays []string) (*Nostr, error) {
	if len(relays) == 0 {
		relays = PublicRelays
	}
	for _, relay := range relays {
		u, err := url.Parse(relay)
		if err != nil || u.Host == "" || u.User != nil || u.Scheme != "wss" && (u.Scheme != "ws" || u.Hostname() != "127.0.0.1") {
			return nil, fmt.Errorf("%q is not a relay address", relay)
		}
	}
	box := &Nostr{relays: relays, done: map[string]time.Time{}}
	return box, b.change(func(me identity, _ *book) error { box.key = me.post; return nil })
}

type event struct {
	ID      string     `json:"id"`
	Author  string     `json:"pubkey"`
	Created int64      `json:"created_at"`
	Kind    int        `json:"kind"`
	Tags    [][]string `json:"tags"`
	Content string     `json:"content"`
	Sig     string     `json:"sig"`
}

func publicHex(key *btcec.PrivateKey) string {
	return hex.EncodeToString(schnorr.SerializePubKey(key.PubKey()))
}

func signEvent(key *btcec.PrivateKey, kind int, tags [][]string, content string, now time.Time) (event, error) {
	e := event{Author: publicHex(key), Created: now.Unix(), Kind: kind, Tags: tags, Content: content}
	// Everything here is hex, base64, a relay address or its challenge. The
	// format wants no HTML escaping, which Go adds unless told not to.
	var raw strings.Builder
	encoder := json.NewEncoder(&raw)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode([]any{0, e.Author, e.Created, e.Kind, e.Tags, e.Content}); err != nil {
		return event{}, err
	}
	sum := sha256.Sum256([]byte(strings.TrimSuffix(raw.String(), "\n")))
	signature, err := schnorr.Sign(key, sum[:])
	if err != nil {
		return event{}, err
	}
	e.ID, e.Sig = hex.EncodeToString(sum[:]), hex.EncodeToString(signature.Serialize())
	return e, nil
}

// Send leaves the letter with every relay and succeeds if any one keeps it.
func (n *Nostr) Send(ctx context.Context, address string, envelope []byte) error {
	once, err := btcec.NewPrivateKey()
	if err != nil {
		return err
	}
	now := time.Now()
	tags := [][]string{{"p", address}, {"expiration", fmt.Sprint(now.Add(letterLasts + 24*time.Hour).Unix())}}
	letter, err := signEvent(once, letterKind, tags, base64.StdEncoding.EncodeToString(envelope), now)
	if err != nil {
		return err
	}
	kept := 0
	for _, err := range n.each(ctx, func(ctx context.Context, relay string) error { return n.publish(ctx, relay, letter) }) {
		if err == nil {
			kept++
		}
	}
	if kept == 0 {
		return errors.New("no relay took the message; it will be tried again")
	}
	return nil
}

// Waiting reads this bun's letters from every relay. It fails only if none
// could be reached, so an empty answer means there is nothing new.
func (n *Nostr) Waiting(ctx context.Context, address string) ([]Letter, error) {
	var mu sync.Mutex
	found := map[string]Letter{}
	reached := 0
	for _, err := range n.each(ctx, func(ctx context.Context, relay string) error {
		contents, err := n.fetch(ctx, relay, address)
		mu.Lock()
		defer mu.Unlock()
		for _, content := range contents {
			raw, decodeErr := base64.StdEncoding.DecodeString(content)
			if decodeErr != nil || len(raw) > maxEnvelope {
				continue
			}
			// Named by what it holds, not by the relay's own ID, so one relay
			// cannot hide a letter by giving its ID to something else.
			sum := sha256.Sum256(raw)
			id := hex.EncodeToString(sum[:])
			found[id] = Letter{ID: id, Envelope: raw}
		}
		return err
	}) {
		if err == nil {
			reached++
		}
	}
	if reached == 0 {
		return nil, errors.New("no relay could be reached")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	letters := make([]Letter, 0, len(found))
	for id, letter := range found {
		if _, done := n.done[id]; !done {
			letters = append(letters, letter)
		}
	}
	return letters, nil
}

// Remove remembers a letter as read. Only its writer could delete it from a
// relay, and that key is gone, so it stays there, locked, until it expires.
func (n *Nostr) Remove(_ context.Context, _, id string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now()
	for old, at := range n.done {
		if now.Sub(at) > 2*letterLasts {
			delete(n.done, old)
		}
	}
	n.done[id] = now
	return nil
}

func (n *Nostr) each(ctx context.Context, call func(context.Context, string) error) []error {
	results := make([]error, len(n.relays))
	var wait sync.WaitGroup
	for i, relay := range n.relays {
		wait.Add(1)
		go func() {
			defer wait.Done()
			ctx, stop := context.WithTimeout(ctx, relayWait)
			defer stop()
			results[i] = call(ctx, relay)
		}()
	}
	wait.Wait()
	return results
}

type relayConn struct {
	conn      *websocket.Conn
	relay     string
	key       *btcec.PrivateKey
	challenge string
	signIn    string
}

func (n *Nostr) dial(ctx context.Context, relay string) (*relayConn, error) {
	conn, _, err := websocket.Dial(ctx, relay, nil)
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(maxRelayMsg)
	return &relayConn{conn: conn, relay: relay, key: n.key}, nil
}

func (c *relayConn) close() { _ = c.conn.CloseNow() }

func (c *relayConn) write(ctx context.Context, parts ...any) error {
	raw, err := json.Marshal(parts)
	if err != nil {
		return err
	}
	return c.conn.Write(ctx, websocket.MessageText, raw)
}

// read returns the next message's name and parts, keeping any sign-in
// challenge on the way.
func (c *relayConn) read(ctx context.Context) (string, []json.RawMessage, error) {
	for {
		_, raw, err := c.conn.Read(ctx)
		if err != nil {
			return "", nil, err
		}
		var parts []json.RawMessage
		if json.Unmarshal(raw, &parts) != nil || len(parts) == 0 {
			continue
		}
		name := text(parts, 0)
		if name == "AUTH" {
			c.challenge = text(parts, 1)
			continue
		}
		return name, parts[1:], nil
	}
}

func text(parts []json.RawMessage, at int) string {
	var value string
	if at < len(parts) {
		_ = json.Unmarshal(parts[at], &value)
	}
	return value
}

// authenticate answers the relay's challenge as key and waits for its yes.
func (c *relayConn) authenticate(ctx context.Context, key *btcec.PrivateKey) error {
	if c.challenge == "" || len(c.challenge) > 512 || c.signIn != "" {
		return errors.New("the relay refused")
	}
	answer, err := signEvent(key, signInKind, [][]string{{"relay", c.relay}, {"challenge", c.challenge}}, "", time.Now())
	if err != nil {
		return err
	}
	c.signIn = answer.ID
	if err := c.write(ctx, "AUTH", answer); err != nil {
		return err
	}
	return c.accepted(ctx, answer.ID)
}

func (c *relayConn) accepted(ctx context.Context, id string) error {
	for {
		name, parts, err := c.read(ctx)
		if err != nil {
			return err
		}
		if name != "OK" || text(parts, 0) != id {
			continue
		}
		var ok bool
		if len(parts) > 1 {
			_ = json.Unmarshal(parts[1], &ok)
		}
		if ok || strings.HasPrefix(text(parts, 2), "duplicate:") {
			return nil
		}
		return refusal(text(parts, 2))
	}
}

type refusal string

func (r refusal) Error() string { return "the relay refused" }

func (r refusal) wantsSignIn() bool { return strings.HasPrefix(string(r), "auth-required:") }

func (n *Nostr) publish(ctx context.Context, relay string, letter event) error {
	c, err := n.dial(ctx, relay)
	if err != nil {
		return err
	}
	defer c.close()
	if err := c.write(ctx, "EVENT", letter); err != nil {
		return err
	}
	err = c.accepted(ctx, letter.ID)
	var refused refusal
	if !errors.As(err, &refused) || !refused.wantsSignIn() {
		return err
	}
	// Signing in as this bun would tell the relay who is writing to whom, so
	// use a key made for this one visit.
	visitor, err := btcec.NewPrivateKey()
	if err != nil {
		return err
	}
	if err := c.authenticate(ctx, visitor); err != nil {
		return err
	}
	if err := c.write(ctx, "EVENT", letter); err != nil {
		return err
	}
	return c.accepted(ctx, letter.ID)
}

func (n *Nostr) fetch(ctx context.Context, relay, address string) ([]string, error) {
	c, err := n.dial(ctx, relay)
	if err != nil {
		return nil, err
	}
	defer c.close()
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	name := hex.EncodeToString(id)
	filter := map[string]any{"kinds": []int{letterKind}, "#p": []string{address}, "since": time.Now().Add(-letterLasts - clockSkew).Unix(), "limit": maxLetters}
	if err := c.write(ctx, "REQ", name, filter); err != nil {
		return nil, err
	}
	var found []string
	for {
		kind, parts, err := c.read(ctx)
		if err != nil {
			return found, err
		}
		if text(parts, 0) != name {
			continue
		}
		switch kind {
		case "EVENT":
			var e event
			if len(parts) > 1 && json.Unmarshal(parts[1], &e) == nil && e.Kind == letterKind && len(found) < maxLetters {
				found = append(found, e.Content)
			}
		case "EOSE":
			return found, nil
		case "CLOSED":
			refused := refusal(text(parts, 1))
			if !refused.wantsSignIn() {
				return found, refused
			}
			if err := c.authenticate(ctx, c.key); err != nil {
				return found, err
			}
			if err := c.write(ctx, "REQ", name, filter); err != nil {
				return found, err
			}
		}
	}
}
