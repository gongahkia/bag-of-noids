package basket

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/coder/websocket"
)

// relay is a small Nostr relay that checks signatures and, like some public
// ones, shows a letter only to the bag it is for.
type relay struct {
	mu     sync.Mutex
	events []event
	guard  bool
	forget bool // says yes to a letter and throws it away
	visits int
}

func verified(e event) bool {
	id, _ := hex.DecodeString(e.ID)
	author, _ := hex.DecodeString(e.Author)
	sig, _ := hex.DecodeString(e.Sig)
	key, err := schnorr.ParsePubKey(author)
	if err != nil {
		return false
	}
	signature, err := schnorr.ParseSignature(sig)
	return err == nil && signature.Verify(id, key)
}

func (r *relay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	conn, err := websocket.Accept(w, req, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	r.mu.Lock()
	r.visits++
	r.mu.Unlock()
	ctx := req.Context()
	say := func(parts ...any) {
		raw, _ := json.Marshal(parts)
		_ = conn.Write(ctx, websocket.MessageText, raw)
	}
	reader := ""
	say("AUTH", "a<b&challenge")
	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var parts []json.RawMessage
		_ = json.Unmarshal(raw, &parts)
		var e event
		switch text(parts, 0) {
		case "AUTH":
			_ = json.Unmarshal(parts[1], &e)
			ok := verified(e) && e.Kind == signInKind && e.Tags[1][1] == "a<b&challenge"
			if ok {
				reader = e.Author
			}
			say("OK", e.ID, ok, "")
		case "EVENT":
			_ = json.Unmarshal(parts[1], &e)
			if r.guard && reader == "" {
				say("OK", e.ID, false, "auth-required: sign in")
				continue
			}
			if verified(e) && !r.forget {
				r.mu.Lock()
				r.events = append(r.events, e)
				r.mu.Unlock()
			}
			say("OK", e.ID, verified(e), "")
		case "REQ":
			var filter map[string]json.RawMessage
			_ = json.Unmarshal(parts[2], &filter)
			var to, ids []string
			_ = json.Unmarshal(filter["#p"], &to)
			_ = json.Unmarshal(filter["ids"], &ids)
			if r.guard && (len(to) == 0 || reader != to[0]) {
				say("CLOSED", text(parts, 1), "auth-required: sign in")
				continue
			}
			r.mu.Lock()
			for _, e := range r.events {
				if slices.Contains(to, e.Tags[0][1]) || slices.Contains(ids, e.ID) {
					say("EVENT", text(parts, 1), e)
				}
			}
			r.mu.Unlock()
			say("EOSE", text(parts, 1))
		}
	}
}

func TestBunsTalkOverRelaysThatNoneOfThemHost(t *testing.T) {
	open, guarded := &relay{}, &relay{guard: true}
	var addresses []string
	for _, r := range []*relay{open, guarded} {
		server := httptest.NewServer(r)
		t.Cleanup(server.Close)
		addresses = append(addresses, "ws"+strings.TrimPrefix(server.URL, "http"))
	}
	// One relay is always down.
	addresses = append(addresses, "ws://127.0.0.1:1")
	c := &clock{time.Now()}
	a, b := bag(t, c), bag(t, c)
	boxes := map[*Basket]*Nostr{}
	for _, one := range []*Basket{a, b} {
		box, err := one.Nostr(addresses)
		if err != nil {
			t.Fatal(err)
		}
		boxes[one] = box
	}
	round := func(bags ...*Basket) {
		for _, one := range bags {
			if err := one.Deliver(context.Background(), boxes[one], nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	code, err := a.Invite("Ana")
	if err != nil {
		t.Fatal(err)
	}
	ana, err := b.Accept(code, "Ben")
	if err != nil {
		t.Fatal(err)
	}
	round(b, a)
	if err := a.Confirm(view(t, a).Friends[0].ID()); err != nil {
		t.Fatal(err)
	}
	round(a, b)
	if _, err := b.Send(ana.ID(), Request{Kind: Question, Text: "Lunch?"}); err != nil {
		t.Fatal(err)
	}
	round(b, a, a)
	if got := view(t, a).Incoming; len(got) != 1 {
		t.Fatalf("the same letter from two relays counted %d times", len(got))
	}
	if open.visits > 4 || guarded.visits > 4 {
		t.Fatalf("connected %d and %d times", open.visits, guarded.visits)
	}
	if len(open.events) != 3 || len(guarded.events) != 3 {
		t.Fatalf("letters did not reach both relays: %d, %d", len(open.events), len(guarded.events))
	}
	for _, e := range open.events {
		if e.Author == boxes[a].address() || e.Author == boxes[b].address() {
			t.Fatal("a relay can tell who wrote a letter")
		}
	}
	if _, err := a.Nostr([]string{"ws://example.com"}); err == nil {
		t.Fatal("a relay without encryption was allowed")
	}
}

func (n *Nostr) address() string { return publicHex(n.key) }

func TestARelayThatThrowsLettersAwayDoesNotCount(t *testing.T) {
	server := httptest.NewServer(&relay{forget: true})
	t.Cleanup(server.Close)
	box, err := bag(t, &clock{time.Now()}).Nostr([]string{"ws" + strings.TrimPrefix(server.URL, "http")})
	if err != nil {
		t.Fatal(err)
	}
	if err := box.Send(context.Background(), box.address(), []byte("letter")); err == nil {
		t.Fatal("a thrown away letter counted as sent")
	}
}
