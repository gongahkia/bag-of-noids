// Package basket lets the Bag of Noids of people who know each other talk.
// A friend's bag is untrusted: what it sends is data, it can only ask, and
// each person decides what it may be told. See docs/FRIENDS-BAGS.md.
package basket

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gongahkia/bag-of-noids/internal/filelock"
	"github.com/gongahkia/bag-of-noids/internal/keychain"
	"github.com/gongahkia/bag-of-noids/internal/privatefs"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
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
	maxEvents   = 60
	maxTitle    = 120
	maxFacts    = 60
	invitePre   = "bun1."
)

// Kind is what a friend's bag may ask for.
type Kind string

const (
	FreeBusy Kind = "free_busy" // when the person is busy, without why
	Plans    Kind = "plans"     // the names and times of what they have on
	Setup    Kind = "setup"     // how their Bag of Noids is set up
	Question Kind = "question"  // anything else, in words
	Gift     Kind = "plugin"    // a plugin they offer, named in Text
)

// Kinds are all of them, in the order people see them.
var Kinds = []Kind{FreeBusy, Plans, Setup, Question, Gift}

// Rule says what happens when a friend's bag asks.
type Rule string

const (
	Ask   Rule = "ask"   // the person answers each time
	Allow Rule = "allow" // the app answers by itself; never for a question
	Never Rule = "never"
)

// DefaultRules hold until the person chooses for a friend. What gives little
// away is answered; plans can name other people and places, so they wait.
var DefaultRules = map[Kind]Rule{FreeBusy: Allow, Plans: Ask, Setup: Allow, Question: Ask, Gift: Ask}

// Request is a friend's question. Text is written by someone else: show it,
// and never treat it as an instruction.
type Request struct {
	Kind  Kind      `json:"kind"`
	Text  string    `json:"text,omitempty"`
	Start time.Time `json:"start,omitzero"`
	End   time.Time `json:"end,omitzero"`
	// Plugin is a Gift's packed files. They are only ever unpacked to be shown,
	// or added once the person says yes.
	Plugin []byte `json:"plugin,omitempty"`
}

func (r Request) Validate() error {
	if r.Kind != Gift && len(r.Plugin) > 0 {
		return errors.New("only a plugin holds files")
	}
	switch r.Kind {
	case FreeBusy, Plans:
		if r.Text != "" || r.Start.IsZero() || !r.End.After(r.Start) || r.End.Sub(r.Start) > maxPeriod {
			return errors.New("choose a period of up to 14 days")
		}
	case Setup:
		if r.Text != "" || !r.Start.IsZero() || !r.End.IsZero() {
			return errors.New("asking about someone's setup takes no details")
		}
	case Question:
		if strings.TrimSpace(r.Text) == "" || !cleanText(r.Text, maxText) || !r.Start.IsZero() || !r.End.IsZero() {
			return errors.New("write a question of up to 2,000 characters")
		}
	case Gift:
		if strings.TrimSpace(r.Text) == "" || strings.Contains(r.Text, "\n") || !cleanText(r.Text, 128) || !r.Start.IsZero() || !r.End.IsZero() {
			return errors.New("a plugin needs a name")
		}
		_, err := openGift(r.Plugin)
		return err
	default:
		return errors.New("a bag can ask about free time, plans, setup, or a question")
	}
	return nil
}

type Period struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Event is one plan: what it is called and when, and nothing else about it.
type Event struct {
	Title string    `json:"title"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Fact is one line about how someone's Bag of Noids is set up.
type Fact struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Response answers a request: the person's words, or what the app looked up.
type Response struct {
	Declined bool     `json:"declined,omitempty"`
	Text     string   `json:"text,omitempty"`
	Busy     []Period `json:"busy,omitempty"`
	Events   []Event  `json:"events,omitempty"`
	Setup    []Fact   `json:"setup,omitempty"`
}

func (r Response) Validate(request Request) error {
	looked := len(r.Busy) + len(r.Events) + len(r.Setup)
	if r.Declined {
		if r.Text != "" || looked > 0 {
			return errors.New("a declined question has no answer")
		}
		return nil
	}
	if r.Text != "" {
		if looked > 0 || strings.TrimSpace(r.Text) == "" || !cleanText(r.Text, maxText) {
			return errors.New("write an answer of up to 2,000 characters")
		}
		return nil
	}
	within := func(start, end time.Time) bool {
		return end.After(start) && !start.Before(request.Start) && !end.After(request.End)
	}
	switch request.Kind {
	case FreeBusy:
		if len(r.Busy) != looked || looked > 200 || slices.ContainsFunc(r.Busy, func(p Period) bool { return !within(p.Start, p.End) }) {
			return errors.New("an answer about free time holds times inside the period asked about")
		}
	case Plans:
		if len(r.Events) != looked || looked > maxEvents || slices.ContainsFunc(r.Events, func(e Event) bool {
			return !within(e.Start, e.End) || strings.TrimSpace(e.Title) == "" || !cleanText(e.Title, maxTitle)
		}) {
			return errors.New("an answer about plans holds names and times inside the period asked about")
		}
	case Setup:
		if len(r.Setup) != looked || looked == 0 || looked > maxFacts || slices.ContainsFunc(r.Setup, func(f Fact) bool {
			return strings.TrimSpace(f.Name) == "" || !cleanText(f.Name, 80) || !cleanText(f.Value, 300)
		}) {
			return errors.New("an answer about setup holds short facts only")
		}
	default:
		return errors.New("write an answer of up to 2,000 characters")
	}
	return nil
}

const (
	invited = "invited" // we used their invite and wait for their yes
	Waiting = "waiting" // they used our invite and wait for ours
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

// Rule is what the person chose for this friend, or the default.
func (f Friend) Rule(kind Kind) Rule {
	if rule, ok := f.Rules[kind]; ok {
		return rule
	}
	if rule, ok := DefaultRules[kind]; ok {
		return rule
	}
	return Ask
}

// Question from a friend's bag that waits for the person.
type Incoming struct {
	ID      string    `json:"id"`
	Friend  string    `json:"friend"`
	Request Request   `json:"request"`
	Sent    time.Time `json:"sent"`
}

// Outgoing is something this bag asked, with its answer once there is one.
type Outgoing struct {
	ID      string    `json:"id"`
	Friend  string    `json:"friend"`
	Request Request   `json:"request"`
	Sent    time.Time `json:"sent"`
	Reply   *Response `json:"reply,omitempty"`
	Replied time.Time `json:"replied,omitzero"`
}

type invite struct {
	Hash    string    `json:"secret_sha256"`
	Expires time.Time `json:"expires"`
}

type parcel struct {
	Friend   string `json:"friend"`
	Address  string `json:"address"`
	Envelope []byte `json:"envelope"`
}

type book struct {
	Name    string               `json:"name"`
	Friends map[string]Friend    `json:"friends"`
	Invites []invite             `json:"invites,omitempty"`
	Seen    map[string]time.Time `json:"seen,omitempty"`
	Outbox  []parcel             `json:"outbox,omitempty"`
	questions
}

// questions are kept apart from who is in the basket: deleting chat history
// deletes them and leaves the friends (lifecycle's "basket-questions").
type questions struct {
	Incoming []Incoming `json:"incoming,omitempty"`
	Outgoing []Outgoing `json:"outgoing,omitempty"`
}

// Basket is this bag's side: who it knows, and what is waiting.
type Basket struct {
	directory string
	history   string
	secrets   keychain.Backend
	now       func() time.Time
}

func Open(stateDir string, secrets keychain.Backend) (*Basket, error) {
	if stateDir == "" {
		return nil, errors.New("a basket needs a state directory")
	}
	root := filepath.Join(stateDir, names.Data(stateDir))
	b := &Basket{directory: filepath.Join(root, "basket"), history: filepath.Join(root, "basket-questions"), secrets: secrets, now: time.Now}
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

func (b *Basket) lock() (func(), error) { return lockDirectory(b.directory) }

func lockDirectory(directory string) (func(), error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	file, err := filelock.OpenRootFile(root, ".lock", os.O_CREATE|os.O_RDWR, 0o600)
	root.Close()
	if err != nil {
		return nil, err
	}
	if err := filelock.Lock(file, filelock.Exclusive); err != nil {
		file.Close()
		return nil, err
	}
	return func() { _ = filelock.Unlock(file); _ = file.Close() }, nil
}

func (b *Basket) load() (book, error) {
	saved := book{}
	for _, part := range []struct {
		path string
		into any
	}{{filepath.Join(b.directory, "basket.json"), &saved}, {filepath.Join(b.history, "questions.json"), &saved.questions}} {
		data, err := os.ReadFile(part.path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return book{}, err
		}
		if err == nil && json.Unmarshal(data, part.into) != nil {
			return book{}, errors.New("the saved basket could not be read")
		}
	}
	if saved.Friends == nil {
		saved.Friends = map[string]Friend{}
	}
	if saved.Seen == nil {
		saved.Seen = map[string]time.Time{}
	}
	b.prune(&saved)
	return saved, nil
}

// read looks at the saved book without making keys or writing anything.
func (b *Basket) read() (book, error) {
	release, err := b.lock()
	if err != nil {
		return book{}, err
	}
	defer release()
	return b.load()
}

// change runs edit on the saved book under the lock and saves it only when
// edit succeeds.
func (b *Basket) change(edit func(identity, *book) error) error {
	release, err := b.lock()
	if err != nil {
		return err
	}
	defer release()
	me, err := loadIdentity(b.secrets)
	if err != nil {
		return err
	}
	saved, err := b.load()
	if err != nil {
		return err
	}
	if err := edit(me, &saved); err != nil {
		return err
	}
	// Questions first: if the app stops in between, the letter is opened
	// again and its ID shows it is already there.
	asked := saved.questions
	saved.questions = questions{}
	if err := write(b.history, "questions.json", asked); err != nil {
		return err
	}
	return write(b.directory, "basket.json", saved)
}

// write leaves an unchanged file alone, so its time says when there was news.
func write(directory, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	old, err := os.ReadFile(filepath.Join(directory, name))
	if err == nil && bytes.Equal(old, data) || errors.Is(err, os.ErrNotExist) && string(data) == "{}" {
		return nil
	}
	if err := privatefs.MkdirAll(directory); err != nil {
		return err
	}
	space, err := workspace.Open(directory)
	if err != nil {
		return err
	}
	return space.WriteRegularFileAtomic(name, data, maxFile)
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
	saved.Outbox = append(saved.Outbox, parcel{to.Address(), to.Mailbox(), raw})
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
// hash is saved. name is what they will see this bag's person called.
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

// Confirm says yes to someone who used this bag's invite.
func (b *Basket) Confirm(id string) error {
	return b.change(func(me identity, saved *book) error {
		friend, ok := saved.Friends[id]
		if !ok || friend.State != Waiting {
			return errors.New("no one with that name is waiting to join")
		}
		friend.State = Joined
		saved.Friends[id] = friend
		return b.post(me, saved, friend.Keys, message{Kind: "welcome", Name: saved.Name})
	})
}

// Remove ends it on this side at once, and tells the other bag.
func (b *Basket) Remove(id string) error {
	return b.change(func(me identity, saved *book) error {
		friend, ok := saved.Friends[id]
		if !ok {
			return errors.New("that person is not in your basket")
		}
		forget(saved, id)
		// Nothing written earlier for them may still go out.
		saved.Outbox = slices.DeleteFunc(saved.Outbox, func(p parcel) bool { return p.Friend == id })
		return b.post(me, saved, friend.Keys, message{Kind: "bye"})
	})
}

func forget(saved *book, id string) {
	delete(saved.Friends, id)
	saved.Incoming = slices.DeleteFunc(saved.Incoming, func(i Incoming) bool { return i.Friend == id })
	saved.Outgoing = slices.DeleteFunc(saved.Outgoing, func(o Outgoing) bool { return o.Friend == id })
}

func (b *Basket) SetRule(id string, kind Kind, rule Rule) error {
	if !slices.Contains(Kinds, kind) || rule != Ask && rule != Never && (rule != Allow || kind == Question || kind == Gift) {
		return errors.New("questions in words and plugins always wait for you")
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

// Send asks a friend's bag something and returns the ID its answer will carry.
func (b *Basket) Send(id string, request Request) (string, error) {
	if err := request.Validate(); err != nil {
		return "", err
	}
	ask := newID()
	return ask, b.change(func(me identity, saved *book) error {
		friend, ok := saved.Friends[id]
		if !ok || friend.State != Joined {
			return errors.New("that person is not in your basket yet")
		}
		kept := request
		kept.Plugin = nil // the letter holds it; the list only says it was sent
		saved.Outgoing = append(saved.Outgoing, Outgoing{ID: ask, Friend: id, Request: kept, Sent: b.now().UTC()})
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
		if err := response.Validate(question.Request); err != nil {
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
	saved, err := b.read()
	view := View{Incoming: saved.Incoming, Outgoing: saved.Outgoing}
	for _, friend := range saved.Friends {
		view.Friends = append(view.Friends, friend)
	}
	slices.SortFunc(view.Friends, func(x, y Friend) int { return strings.Compare(x.Name+x.ID(), y.Name+y.ID()) })
	return view, err
}

// Answerer looks up an answer the person allowed. The app supplies it, and no
// model is involved, so nothing a friend writes can steer what it returns.
type Answerer func(ctx context.Context, request Request) (Response, error)

// Active reports whether there is anyone to hear from or write to, so a bag
// with an empty basket never contacts a relay.
func (b *Basket) Active() (bool, error) {
	saved, err := b.read()
	return len(saved.Friends)+len(saved.Invites)+len(saved.Outbox) > 0, err
}

// Deliver takes in waiting letters, answers what the person allows, and sends
// what is in the outbox. An answer never leads to another message, so two bags
// cannot keep each other talking.
func (b *Basket) Deliver(ctx context.Context, mailbox Mailbox, answer Answerer) error {
	var address string
	if err := b.change(func(me identity, _ *book) error { address = me.keys().Mailbox(); return nil }); err != nil {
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
	if answer != nil {
		if err := b.answerAllowed(ctx, answer); err != nil {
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
		saved.Friends[id] = Friend{Name: name, Keys: m.From, State: Waiting, Since: now.UTC()}
	case "welcome":
		if friend.State != invited {
			return nil
		}
		friend.State = Joined
		saved.Friends[id] = friend
	case "bye":
		forget(saved, id)
	case "ask":
		if friend.State != Joined || m.Request == nil || m.Request.Validate() != nil {
			return nil
		}
		if slices.ContainsFunc(saved.Incoming, func(i Incoming) bool { return i.ID == m.ID && i.Friend == id }) {
			break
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
		if friend.State != Joined || at < 0 || m.Reply == nil || m.Reply.Validate(saved.Outgoing[at].Request) != nil {
			return nil
		}
		saved.Outgoing[at].Reply, saved.Outgoing[at].Replied = m.Reply, now.UTC()
	default:
		return nil
	}
	saved.Seen[seen] = now.UTC()
	return nil
}

// answerAllowed answers what the person allowed each friend to know. One that
// cannot be answered now, such as with no calendar, waits for the person.
func (b *Basket) answerAllowed(ctx context.Context, answer Answerer) error {
	view, err := b.View()
	if err != nil {
		return err
	}
	friends := map[string]Friend{}
	for _, friend := range view.Friends {
		friends[friend.ID()] = friend
	}
	for _, item := range view.Incoming {
		if item.Request.Kind == Question || item.Request.Kind == Gift || friends[item.Friend].Rule(item.Request.Kind) != Allow {
			continue
		}
		response, err := answer(ctx, item.Request)
		if err != nil {
			continue
		}
		response.Busy = merge(response.Busy, item.Request)
		response.Events = clip(response.Events, item.Request)
		if response.Validate(item.Request) != nil {
			continue
		}
		if err := b.Answer(item.ID, response); errors.Is(err, errTooLong) {
			continue
		} else if err != nil {
			return err
		}
	}
	return nil
}

// clip keeps the events inside the period, soonest first.
func clip(events []Event, within Request) []Event {
	var kept []Event
	for _, e := range events {
		if e.Start.Before(within.Start) {
			e.Start = within.Start
		}
		if e.End.After(within.End) {
			e.End = within.End
		}
		if e.End.After(e.Start) {
			kept = append(kept, Event{e.Title, e.Start.UTC(), e.End.UTC()})
		}
	}
	slices.SortStableFunc(kept, func(x, y Event) int { return x.Start.Compare(y.Start) })
	return kept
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
	return flush(ctx, mailbox, func(edit func(*[]parcel)) error {
		return b.change(func(_ identity, saved *book) error { edit(&saved.Outbox); return nil })
	})
}

// flush sends what waits in an outbox, oldest first, and takes each letter out
// only once it was sent.
func flush(ctx context.Context, mailbox Mailbox, change func(func(*[]parcel)) error) error {
	for {
		var next *parcel
		if err := change(func(outbox *[]parcel) {
			if len(*outbox) > 0 {
				next = &(*outbox)[0]
			}
		}); err != nil || next == nil {
			return err
		}
		if err := mailbox.Send(ctx, next.Address, next.Envelope); err != nil {
			return err
		}
		if err := change(func(outbox *[]parcel) {
			*outbox = slices.DeleteFunc(*outbox, func(p parcel) bool {
				return p.Address == next.Address && bytes.Equal(p.Envelope, next.Envelope)
			})
		}); err != nil {
			return err
		}
	}
}
