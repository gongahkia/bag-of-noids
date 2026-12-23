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
var PublicRelays = []string{"wss://nos.lol", "wss://relay.primal.net", "wss://nostr.mom", "wss://offchain.pub"}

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
	key    *btcec.PrivateKey // proves to a relay that this bag may read its letters

	mu   sync.Mutex
	done map[string]time.Time

	// Open connections, reused until Close: relays limit how often one
	// computer may connect. Writing has its own, so that proving who reads
	// here never says who wrote a letter.
	open sync.Map // relay + purpose → *line
}

type line struct {
	sync.Mutex
	conn *relayConn
	down error // it failed since the last Close, so it is not waited for again
}

// Close hangs up. The next call connects again.
func (n *Nostr) Close() {
	n.open.Range(func(_, value any) bool {
		l := value.(*line)
		l.Lock()
		defer l.Unlock()
		l.down = nil
		if l.conn != nil {
			l.conn.close()
			l.conn = nil
		}
		return true
	})
}

// with runs call on the connection for this purpose, making one if needed. A
// kept connection may have been dropped by the relay, so it gets a second go.
func (n *Nostr) with(ctx context.Context, relay, purpose string, call func(*relayConn) error) error {
	value, _ := n.open.LoadOrStore(relay+" "+purpose, &line{})
	l := value.(*line)
	l.Lock()
	defer l.Unlock()
	if l.down != nil {
		return l.down
	}
	for {
		reused := l.conn != nil
		if !reused {
			conn, err := n.dial(ctx, relay)
			if err != nil {
				l.down = err
				return err
			}
			l.conn = conn
		}
		err := call(l.conn)
		var refused refusal
		if err == nil || errors.As(err, &refused) {
			return err
		}
		l.conn.close()
		l.conn = nil
		if !reused || ctx.Err() != nil {
			l.down = err
			return err
		}
	}
}

// Nostr opens this bag's mailbox on relays, or on the public ones if none are
// given. Only wss:// is allowed, or ws:// to this computer for tests.
func (b *Basket) Nostr(relays []string) (*Nostr, error) {
	return openNostr(relays, func(box *Nostr) error {
		return b.change(func(me identity, _ *book) error { box.key = me.post; return nil })
	})
}

func openNostr(relays []string, key func(*Nostr) error) (*Nostr, error) {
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
	return box, key(box)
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

// Waiting reads this bag's letters from every relay. It fails only if none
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
	challenge string
	signIn    string
}

func (n *Nostr) dial(ctx context.Context, relay string) (*relayConn, error) {
	conn, _, err := websocket.Dial(ctx, relay, nil)
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(maxRelayMsg)
	return &relayConn{conn: conn, relay: relay}, nil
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
	return n.with(ctx, relay, "write", func(c *relayConn) error {
		if err := c.offer(ctx, letter); err != nil {
			return err
		}
		return c.kept(ctx, letter.ID)
	})
}

func (c *relayConn) offer(ctx context.Context, letter event) error {
	if err := c.write(ctx, "EVENT", letter); err != nil {
		return err
	}
	err := c.accepted(ctx, letter.ID)
	var refused refusal
	if !errors.As(err, &refused) || !refused.wantsSignIn() {
		return err
	}
	// Signing in as this bag would tell the relay who is writing to whom, so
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

// kept reads the letter back. Some relays say yes and throw it away, and one
// that did would lose a message if it were the only one reached. A relay that
// shows letters only to their reader cannot be checked, so its yes counts.
func (c *relayConn) kept(ctx context.Context, id string) error {
	found, err := c.request(ctx, map[string]any{"ids": []string{id}, "limit": 1})
	var refused refusal
	if errors.As(err, &refused) {
		if refused.wantsSignIn() || strings.HasPrefix(string(refused), "restricted:") {
			return nil
		}
	}
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return refusal("the letter was not kept")
	}
	return nil
}

func (n *Nostr) fetch(ctx context.Context, relay, address string) (found []string, err error) {
	filter := map[string]any{"kinds": []int{letterKind}, "#p": []string{address}, "since": time.Now().Add(-letterLasts - clockSkew).Unix(), "limit": maxLetters}
	err = n.with(ctx, relay, "read", func(c *relayConn) error {
		var err error
		found, err = c.request(ctx, filter)
		var refused refusal
		if !errors.As(err, &refused) || !refused.wantsSignIn() {
			return err
		}
		if err := c.authenticate(ctx, n.key); err != nil {
			return err
		}
		found, err = c.request(ctx, filter)
		return err
	})
	return found, err
}

// request returns the contents of the letters that match, once the relay has
// sent all it holds.
func (c *relayConn) request(ctx context.Context, filter map[string]any) ([]string, error) {
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	name := hex.EncodeToString(id)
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
			return found, c.write(ctx, "CLOSE", name)
		case "CLOSED":
			return found, refusal(text(parts, 1))
		}
	}
}
