// Package basket lets the Hot Cross Buns of people who know each other talk.
// A friend's bun is untrusted: what it sends is data, it can only ask, and
// each person decides what it may be told. See docs/BASKET-OF-BUNS.md.
package basket

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gongahkia/hot-cross-buns/internal/filelock"
	"github.com/gongahkia/hot-cross-buns/internal/keychain"
	"github.com/gongahkia/hot-cross-buns/internal/privatefs"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

const (
	InviteLasts = 24 * time.Hour
	// Letters wait while a laptop is asleep, but not for ever. IDs are
	// remembered for longer than this, so an old letter is never new again.
	letterLasts = 7 * 24 * time.Hour
	clockSkew   = 10 * time.Minute
	AsksPerDay  = 20
	maxFriends  = 100
	maxInvites  = 10
	maxWaiting  = 20
	maxText     = 2000
	maxPeriod   = 14 * 24 * time.Hour
	maxFile     = 8 << 20
	invitePre   = "bun1."
)

// Kind is what a friend's bun may ask for.
type Kind string

const (
	FreeBusy Kind = "free_busy"
	Question Kind = "question"
)

// Rule says what happens when a friend's bun asks.
type Rule string

const (
	Ask   Rule = "ask"   // the person answers each time
	Allow Rule = "allow" // the app answers by itself; free or busy only
	Never Rule = "never"
)

// Request is a friend's question. Text is written by someone else: show it,
// and never treat it as an instruction.
type Request struct {
	Kind  Kind      `json:"kind"`
	Text  string    `json:"text,omitempty"`
	Start time.Time `json:"start,omitzero"`
	End   time.Time `json:"end,omitzero"`
}

func (r Request) validate() error {
	switch r.Kind {
	case FreeBusy:
		if r.Text != "" || r.Start.IsZero() || !r.End.After(r.Start) || r.End.Sub(r.Start) > maxPeriod {
			return errors.New("choose a period of up to 14 days")
		}
	case Question:
		if strings.TrimSpace(r.Text) == "" || !cleanText(r.Text, maxText) || !r.Start.IsZero() || !r.End.IsZero() {
			return errors.New("write a question of up to 2,000 characters")
		}
	default:
		return errors.New("a bun can only ask when someone is free, or a question")
	}
	return nil
}

type Period struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Response answers a request. Busy holds times only, never what they are.
type Response struct {
	Declined bool     `json:"declined,omitempty"`
	Text     string   `json:"text,omitempty"`
	Busy     []Period `json:"busy,omitempty"`
}

func (r Response) validate(request Request) error {
	if r.Declined {
		if r.Text != "" || len(r.Busy) > 0 {
			return errors.New("a declined question has no answer")
		}
		return nil
	}
	if request.Kind == Question {
		if len(r.Busy) > 0 || strings.TrimSpace(r.Text) == "" || !cleanText(r.Text, maxText) {
			return errors.New("write an answer of up to 2,000 characters")
		}
		return nil
	}
	if r.Text != "" || len(r.Busy) > 500 {
		return errors.New("an answer about free time holds times only")
	}
	for _, busy := range r.Busy {
		if !busy.End.After(busy.Start) || busy.Start.Before(request.Start) || busy.End.After(request.End) {
			return errors.New("a busy time is outside the period asked about")
		}
	}
	return nil
}

const (
	invited = "invited" // we used their invite and wait for their yes
	waiting = "waiting" // they used our invite and wait for ours
	Joined  = "joined"
)

type Friend struct {
	Name  string        `json:"name"`
	Keys  Keys          `json:"keys"`
	State string        `json:"state"`
	Rules map[Kind]Rule `json:"rules,omitempty"`
	Since time.Time     `json:"since"`
	Asked []time.Time   `json:"asked,omitempty"` // their recent asks, for the daily limit
}

func (f Friend) ID() string { return f.Keys.Address() }

// Rule falls back to asking the person, for anything not chosen yet.
func (f Friend) Rule(kind Kind) Rule {
	if rule, ok := f.Rules[kind]; ok {
		return rule
	}
	return Ask
}

// Question from a friend's bun that waits for the person.
type Incoming struct {
	ID      string    `json:"id"`
	Friend  string    `json:"friend"`
	Request Request   `json:"request"`
	Sent    time.Time `json:"sent"`
}

// Outgoing is something this bun asked, with its answer once there is one.
type Outgoing struct {
	ID      string    `json:"id"`
	Friend  string    `json:"friend"`
	Request Request   `json:"request"`
	Sent    time.Time `json:"sent"`
	Reply   *Response `json:"reply,omitempty"`
}

type invite struct {
	Hash    string    `json:"secret_sha256"`
	Expires time.Time `json:"expires"`
}

type parcel struct {
	Address  string `json:"address"`
	Envelope []byte `json:"envelope"`
}

type book struct {
	Name     string               `json:"name"`
	Friends  map[string]Friend    `json:"friends"`
	Invites  []invite             `json:"invites,omitempty"`
	Incoming []Incoming           `json:"incoming,omitempty"`
	Outgoing []Outgoing           `json:"outgoing,omitempty"`
	Seen     map[string]time.Time `json:"seen,omitempty"`
	Outbox   []parcel             `json:"outbox,omitempty"`
}

// Basket is this bun's side: who it knows, and what is waiting.
type Basket struct {
	directory string
	secrets   keychain.Backend
	now       func() time.Time
}

func Open(stateDir string, secrets keychain.Backend) (*Basket, error) {
	if stateDir == "" {
		return nil, errors.New("a basket needs a state directory")
	}
	b := &Basket{directory: filepath.Join(stateDir, "hot-cross-buns", "basket"), secrets: secrets, now: time.Now}
	return b, privatefs.MkdirAll(b.directory)
}

func newID() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw) // never fails since Go 1.24
	return hex.EncodeToString(raw)
}

func cleanText(text string, limit int) bool {
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > limit {
		return false
	}
	return !strings.ContainsFunc(text, func(r rune) bool {
		return r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r) && r != '\u200d')
	})
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, "\n\t") || !cleanText(name, 40) {
		return "", errors.New("use a name of up to 40 characters")
	}
	return name, nil
}

// change runs edit on the saved book under the lock and saves it only when
// edit succeeds.
func (b *Basket) change(edit func(identity, *book) error) error {
	root, err := os.OpenRoot(b.directory)
	if err != nil {
		return err
	}
	file, err := filelock.OpenRootFile(root, ".lock", os.O_CREATE|os.O_RDWR, 0o600)
	root.Close()
	if err != nil {
		return err
	}
	defer file.Close()
	if err := filelock.Lock(file, filelock.Exclusive); err != nil {
		return err
	}
	defer func() { _ = filelock.Unlock(file) }()
	me, err := loadIdentity(b.secrets)
	if err != nil {
		return err
	}
	var saved book
	data, err := os.ReadFile(filepath.Join(b.directory, "basket.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil && json.Unmarshal(data, &saved) != nil {
		return errors.New("the saved basket could not be read")
	}
	if saved.Friends == nil {
		saved.Friends = map[string]Friend{}
	}
	if saved.Seen == nil {
		saved.Seen = map[string]time.Time{}
	}
	b.prune(&saved)
	if err := edit(me, &saved); err != nil {
		return err
	}
	if data, err = json.Marshal(saved); err != nil {
		return err
	}
	space, err := workspace.Open(b.directory)
	if err != nil {
		return err
	}
	return space.WriteRegularFileAtomic("basket.json", data, maxFile)
}

func (b *Basket) prune(saved *book) {
	now := b.now()
	saved.Invites = slices.DeleteFunc(saved.Invites, func(i invite) bool { return !now.Before(i.Expires) })
	saved.Incoming = slices.DeleteFunc(saved.Incoming, func(i Incoming) bool { return now.Sub(i.Sent) > letterLasts })
	saved.Outgoing = slices.DeleteFunc(saved.Outgoing, func(o Outgoing) bool { return now.Sub(o.Sent) > 2*letterLasts })
	for id, at := range saved.Seen {
		if now.Sub(at) > 2*letterLasts {
			delete(saved.Seen, id)
		}
	}
}

// post puts a message in the saved outbox. Deliver sends it, so a closed app
// or a lost connection never loses an answer the person gave.
func (b *Basket) post(me identity, saved *book, to Keys, m message) error {
	if m.ID == "" {
		m.ID = newID()
	}
	m.Sent = b.now().UTC()
	raw, err := me.seal(to, m)
	if err != nil {
		return err
	}
	if len(saved.Outbox) >= 200 {
		return errors.New("too many messages are waiting to be sent")
	}
	saved.Outbox = append(saved.Outbox, parcel{to.Address(), raw})
	return nil
}

type inviteCode struct {
	Keys    Keys      `json:"keys"`
	Name    string    `json:"name"`
	Secret  string    `json:"secret"`
	Expires time.Time `json:"expires"`
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte("basket invite\x00" + secret))
	return hex.EncodeToString(sum[:])
}

// Invite makes a code for one person, good for one use within a day. Only its
// hash is saved. name is what they will see this bun's person called.
func (b *Basket) Invite(name string) (code string, err error) {
	if name, err = cleanName(name); err != nil {
		return "", err
	}
	err = b.change(func(me identity, saved *book) error {
		if len(saved.Invites) >= maxInvites {
			return errors.New("too many invites are open; wait for one to be used or to run out")
		}
		made := inviteCode{Keys: me.keys(), Name: name, Secret: newID(), Expires: b.now().Add(InviteLasts).UTC()}
		raw, err := json.Marshal(made)
		if err != nil {
			return err
		}
		saved.Name = name
		saved.Invites = append(saved.Invites, invite{Hash: hashSecret(made.Secret), Expires: made.Expires})
		code = invitePre + base64.RawURLEncoding.EncodeToString(raw)
		return nil
	})
	return code, err
}

// Accept uses a friend's code. They still have to say yes on their side.
func (b *Basket) Accept(code, name string) (Friend, error) {
	name, err := cleanName(name)
	if err != nil {
		return Friend{}, err
	}
	var from inviteCode
	encoded, ok := strings.CutPrefix(strings.TrimSpace(code), invitePre)
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if !ok || err != nil || len(raw) > 4096 || json.Unmarshal(raw, &from) != nil || !from.Keys.valid() || from.Secret == "" {
		return Friend{}, errors.New("this is not a basket invite")
	}
	if from.Name, err = cleanName(from.Name); err != nil {
		return Friend{}, errors.New("this is not a basket invite")
	}
	if !b.now().Before(from.Expires) {
		return Friend{}, errors.New("this invite has run out; ask for a new one")
	}
	friend := Friend{Name: from.Name, Keys: from.Keys, State: invited, Since: b.now().UTC()}
	return friend, b.change(func(me identity, saved *book) error {
		if friend.ID() == me.keys().Address() {
			return errors.New("this is your own invite; send it to someone else")
		}
		if saved.Friends[friend.ID()].State == Joined {
			return errors.New("you are already in a basket together")
		}
		if len(saved.Friends) >= maxFriends {
			return errors.New("the basket is full")
		}
		saved.Name = name
		saved.Friends[friend.ID()] = friend
		return b.post(me, saved, friend.Keys, message{Kind: "hello", Secret: from.Secret, Name: name})
	})
}

// Confirm says yes to someone who used this bun's invite.
func (b *Basket) Confirm(id string) error {
	return b.change(func(me identity, saved *book) error {
		friend, ok := saved.Friends[id]
		if !ok || friend.State != waiting {
			return errors.New("no one with that name is waiting to join")
		}
		friend.State = Joined
		saved.Friends[id] = friend
		return b.post(me, saved, friend.Keys, message{Kind: "welcome", Name: saved.Name})
	})
}

// Remove ends it on this side at once, and tells the other bun.
func (b *Basket) Remove(id string) error {
	return b.change(func(me identity, saved *book) error {
		friend, ok := saved.Friends[id]
		if !ok {
			return errors.New("that person is not in your basket")
		}
		forget(saved, id)
		// Nothing written earlier for them may still go out.
		saved.Outbox = slices.DeleteFunc(saved.Outbox, func(p parcel) bool { return p.Address == id })
		return b.post(me, saved, friend.Keys, message{Kind: "bye"})
	})
}

func forget(saved *book, id string) {
	delete(saved.Friends, id)
	saved.Incoming = slices.DeleteFunc(saved.Incoming, func(i Incoming) bool { return i.Friend == id })
	saved.Outgoing = slices.DeleteFunc(saved.Outgoing, func(o Outgoing) bool { return o.Friend == id })
}

func (b *Basket) SetRule(id string, kind Kind, rule Rule) error {
	if kind != FreeBusy && kind != Question || rule != Ask && rule != Never && (rule != Allow || kind != FreeBusy) {
		return errors.New("only questions about free time can be answered without you")
	}
	return b.change(func(_ identity, saved *book) error {
		friend, ok := saved.Friends[id]
		if !ok {
			return errors.New("that person is not in your basket")
		}
		if friend.Rules == nil {
			friend.Rules = map[Kind]Rule{}
		}
		friend.Rules[kind] = rule
		saved.Friends[id] = friend
		return nil
	})
}

// Send asks a friend's bun something and returns the ID its answer will carry.
func (b *Basket) Send(id string, request Request) (string, error) {
	if err := request.validate(); err != nil {
		return "", err
	}
	ask := newID()
	return ask, b.change(func(me identity, saved *book) error {
		friend, ok := saved.Friends[id]
		if !ok || friend.State != Joined {
			return errors.New("that person is not in your basket yet")
		}
		saved.Outgoing = append(saved.Outgoing, Outgoing{ID: ask, Friend: id, Request: request, Sent: b.now().UTC()})
		return b.post(me, saved, friend.Keys, message{ID: ask, Kind: "ask", Request: &request})
	})
}

// Answer replies to a waiting question, once.
func (b *Basket) Answer(ask string, response Response) error {
	return b.change(func(me identity, saved *book) error {
		at := slices.IndexFunc(saved.Incoming, func(i Incoming) bool { return i.ID == ask })
		if at < 0 {
			return errors.New("that question is no longer waiting")
		}
		question := saved.Incoming[at]
		if err := response.validate(question.Request); err != nil {
			return err
		}
		saved.Incoming = slices.Delete(saved.Incoming, at, at+1)
		return b.post(me, saved, saved.Friends[question.Friend].Keys, message{Kind: "answer", Ask: ask, Reply: &response})
	})
}

// View is a copy of what the person can see.
type View struct {
	Friends  []Friend
	Incoming []Incoming
	Outgoing []Outgoing
}

func (b *Basket) View() (View, error) {
	var view View
	err := b.change(func(_ identity, saved *book) error {
		for _, friend := range saved.Friends {
			view.Friends = append(view.Friends, friend)
		}
		slices.SortFunc(view.Friends, func(x, y Friend) int { return strings.Compare(x.Name+x.ID(), y.Name+y.ID()) })
		view.Incoming, view.Outgoing = saved.Incoming, saved.Outgoing
		return nil
	})
	return view, err
}

// FreeTime reads the person's busy times. The app supplies it; no model is
// involved, so nothing a friend writes can steer what it returns.
type FreeTime func(ctx context.Context, start, end time.Time) ([]Period, error)

// Deliver takes in waiting letters, answers what the person allows, and sends
// what is in the outbox. An answer never leads to another message, so two buns
// cannot keep each other talking.
func (b *Basket) Deliver(ctx context.Context, mailbox Mailbox, free FreeTime) error {
	var address string
	if err := b.change(func(me identity, _ *book) error { address = me.keys().Address(); return nil }); err != nil {
		return err
	}
	letters, err := mailbox.Waiting(ctx, address)
	if err != nil {
		return err
	}
	for _, letter := range letters {
		// Saved first, removed after: a crash between the two repeats the
		// letter, and its remembered ID drops the repeat.
		if err := b.change(func(me identity, saved *book) error { return b.take(me, saved, letter.Envelope) }); err != nil {
			return err
		}
		if err := mailbox.Remove(ctx, address, letter.ID); err != nil {
			return err
		}
	}
	if free != nil {
		if err := b.answerAllowed(ctx, free); err != nil {
			return err
		}
	}
	return b.flush(ctx, mailbox)
}

// take handles one letter. A letter that breaks a rule is dropped without a
// reply, so a stranger learns nothing; only a failure to save is an error.
func (b *Basket) take(me identity, saved *book, raw []byte) error {
	m, err := me.open(raw)
	if err != nil {
		return nil
	}
	now, id := b.now(), m.From.Address()
	if m.Sent.After(now.Add(clockSkew)) || now.Sub(m.Sent) > letterLasts {
		return nil
	}
	seen := id + ":" + m.ID
	if _, repeat := saved.Seen[seen]; repeat {
		return nil
	}
	friend, known := saved.Friends[id]
	if !known && m.Kind != "hello" {
		return nil
	}
	switch m.Kind {
	case "hello":
		name, err := cleanName(m.Name)
		at := slices.IndexFunc(saved.Invites, func(i invite) bool {
			return subtle.ConstantTimeCompare([]byte(i.Hash), []byte(hashSecret(m.Secret))) == 1
		})
		if err != nil || at < 0 || known && friend.State == Joined || len(saved.Friends) >= maxFriends {
			return nil
		}
		saved.Invites = slices.Delete(saved.Invites, at, at+1)
		saved.Friends[id] = Friend{Name: name, Keys: m.From, State: waiting, Since: now.UTC()}
	case "welcome":
		if friend.State != invited {
			return nil
		}
		friend.State = Joined
		saved.Friends[id] = friend
	case "bye":
		forget(saved, id)
	case "ask":
		if friend.State != Joined || m.Request == nil || m.Request.validate() != nil {
			return nil
		}
		friend.Asked = slices.DeleteFunc(friend.Asked, func(at time.Time) bool { return now.Sub(at) >= 24*time.Hour })
		pending := 0
		for _, item := range saved.Incoming {
			if item.Friend == id {
				pending++
			}
		}
		if len(friend.Asked) >= AsksPerDay || pending >= maxWaiting {
			break
		}
		friend.Asked = append(friend.Asked, now.UTC())
		saved.Friends[id] = friend
		if friend.Rule(m.Request.Kind) == Never {
			if err := b.post(me, saved, friend.Keys, message{Kind: "answer", Ask: m.ID, Reply: &Response{Declined: true}}); err != nil {
				return err
			}
			break
		}
		saved.Incoming = append(saved.Incoming, Incoming{ID: m.ID, Friend: id, Request: *m.Request, Sent: now.UTC()})
	case "answer":
		at := slices.IndexFunc(saved.Outgoing, func(o Outgoing) bool { return o.ID == m.Ask && o.Friend == id && o.Reply == nil })
		if friend.State != Joined || at < 0 || m.Reply == nil || m.Reply.validate(saved.Outgoing[at].Request) != nil {
			return nil
		}
		saved.Outgoing[at].Reply = m.Reply
	default:
		return nil
	}
	saved.Seen[seen] = now.UTC()
	return nil
}

// answerAllowed answers free-time questions from friends the person allowed.
// One that cannot be answered now, such as with no calendar, keeps waiting.
func (b *Basket) answerAllowed(ctx context.Context, free FreeTime) error {
	view, err := b.View()
	if err != nil {
		return err
	}
	allowed := map[string]bool{}
	for _, friend := range view.Friends {
		allowed[friend.ID()] = friend.State == Joined && friend.Rule(FreeBusy) == Allow
	}
	for _, item := range view.Incoming {
		if item.Request.Kind != FreeBusy || !allowed[item.Friend] {
			continue
		}
		busy, err := free(ctx, item.Request.Start, item.Request.End)
		if err != nil {
			continue
		}
		if err := b.Answer(item.ID, Response{Busy: merge(busy, item.Request)}); err != nil {
			return err
		}
	}
	return nil
}

// merge clips busy times to the period and joins the ones that touch, so an
// answer does not give away how many events there are.
func merge(busy []Period, within Request) []Period {
	var clipped, joined []Period
	for _, p := range busy {
		if p.Start.Before(within.Start) {
			p.Start = within.Start
		}
		if p.End.After(within.End) {
			p.End = within.End
		}
		if p.End.After(p.Start) {
			clipped = append(clipped, Period{p.Start.UTC(), p.End.UTC()})
		}
	}
	slices.SortFunc(clipped, func(x, y Period) int { return x.Start.Compare(y.Start) })
	for _, p := range clipped {
		if last := len(joined) - 1; last >= 0 && !p.Start.After(joined[last].End) {
			if p.End.After(joined[last].End) {
				joined[last].End = p.End
			}
			continue
		}
		joined = append(joined, p)
	}
	return joined
}

func (b *Basket) flush(ctx context.Context, mailbox Mailbox) error {
	for {
		var next *parcel
		if err := b.change(func(_ identity, saved *book) error {
			if len(saved.Outbox) > 0 {
				next = &saved.Outbox[0]
			}
			return nil
		}); err != nil || next == nil {
			return err
		}
		if err := mailbox.Send(ctx, next.Address, next.Envelope); err != nil {
			return err
		}
		if err := b.change(func(_ identity, saved *book) error {
			saved.Outbox = slices.DeleteFunc(saved.Outbox, func(p parcel) bool {
				return p.Address == next.Address && string(p.Envelope) == string(next.Envelope)
			})
			return nil
		}); err != nil {
			return err
		}
	}
}
