package basket

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/keychain"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"github.com/gongahkia/bag-of-noids/internal/privatefs"
)

// A person's own laptops, paired so that one can hand a task to another. They
// use the friends' letters and relays, but nothing else of theirs: other keys,
// other mailboxes, other signatures and another pairing. A friend can never
// become a laptop. See docs/YOUR-LAPTOPS.md.

const (
	PairingLasts  = 10 * time.Minute
	lookingLasts  = 24 * time.Hour
	TasksPerDay   = 50
	maxLaptops    = 10
	maxFolders    = 30
	maxOpenTasks  = 20
	maxTaskText   = 8 << 10
	MaxResultText = 48 << 10
	MaxResultFile = 128 << 10
	maxResult     = 256 << 10
	resultPart    = 9000 // what fits a letter once locked
	laptopPre     = "laptop1."
	laptopKeyName = "laptops-identity-v1"
	laptopContext = "bag-of-noids laptop message v1\x00"
)

// TaskState is where a task given to another laptop has got to.
type TaskState string

const (
	Looking    TaskState = "looking" // no laptop has taken it yet
	Sent       TaskState = "sent"    // given to one, which has not said it has it
	NeedsYes   TaskState = "waiting" // that laptop asks its person first
	Working    TaskState = "working"
	Done       TaskState = "done"
	Failed     TaskState = "failed"
	Declined   TaskState = "declined"
	Cancelled  TaskState = "cancelled"
	Unanswered TaskState = "unanswered" // nothing awake could take it in a day
)

func (s TaskState) Open() bool {
	return s == Looking || s == Sent || s == NeedsYes || s == Working
}

// Folder is one this laptop lets the person's other laptops use. They learn
// its name, never where it is.
type Folder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type Laptop struct {
	Name    string      `json:"name"`
	Keys    Keys        `json:"keys"`
	State   string      `json:"state"`
	Rule    Rule        `json:"rule"` // what happens when it sends a task here
	Check   string      `json:"check,omitempty"`
	Folders []string    `json:"folders,omitempty"`
	Since   time.Time   `json:"since"`
	Heard   time.Time   `json:"heard,omitzero"`
	Asked   []time.Time `json:"asked,omitempty"`
}

func (l Laptop) ID() string { return l.Keys.Address() }

// Task is what one laptop asks of another. File names a file to make, if one
// is wanted.
type Task struct {
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
	Folder string `json:"folder,omitempty"`
	File   string `json:"file,omitempty"`
}

func (t Task) Validate() error {
	if title := strings.TrimSpace(t.Title); title == "" || strings.ContainsAny(title, "\n\t") || !cleanText(title, 100) {
		return errors.New("give the task a short title")
	}
	if strings.TrimSpace(t.Prompt) == "" || len(t.Prompt) > maxTaskText || !cleanText(t.Prompt, maxTaskText) {
		return errors.New("describe the task in up to 8 KB of text")
	}
	if t.Folder != "" {
		if _, err := cleanName(t.Folder); err != nil {
			return errors.New("choose a folder by the name the other laptop gave it")
		}
	}
	if t.File != "" && !plainFile(t.File) {
		return errors.New("name one file to make, such as summary.md, with no folders")
	}
	return nil
}

func plainFile(name string) bool {
	return cleanText(name, 100) && name == strings.TrimSpace(name) && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, "/\\:\n\t") && filepath.Base(name) == name && filepath.Ext(name) != ""
}

type File struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// Result is what comes back. Its text can hold words from files or web pages,
// so it is information for the person, never an instruction.
type Result struct {
	Failed bool   `json:"failed,omitempty"`
	Text   string `json:"text"`
	File   *File  `json:"file,omitempty"`
}

func (r Result) validate(task Task) error {
	if strings.TrimSpace(r.Text) == "" || len(r.Text) > MaxResultText || !cleanText(r.Text, MaxResultText) ||
		r.File != nil && (r.File.Name != task.File || !plainFile(r.File.Name) || len(r.File.Data) > MaxResultFile) {
		return errors.New("the result is not one a laptop can send back")
	}
	return nil
}

// Asked is a task this laptop gave away.
type Asked struct {
	ID           string    `json:"id"`
	Laptop       string    `json:"laptop,omitempty"` // empty until one takes it
	Conversation string    `json:"conversation,omitempty"`
	Task         Task      `json:"task"`
	State        TaskState `json:"state"`
	Note         string    `json:"note,omitempty"`
	Sent         time.Time `json:"sent"`
	Changed      time.Time `json:"changed"`
	Result       *Result   `json:"result,omitempty"`
	Told         bool      `json:"told,omitempty"` // the person has been told how it ended
	parts
}

type parts struct {
	Sum    string         `json:"sum,omitempty"`
	Total  int            `json:"total,omitempty"`
	Pieces map[int][]byte `json:"pieces,omitempty"`
}

// Work is a task another laptop gave this one.
type Work struct {
	ID    string    `json:"id"`
	From  string    `json:"from"`
	Task  Task      `json:"task"`
	State TaskState `json:"state"` // waiting or working
	Sent  time.Time `json:"sent"`
}

type errand struct {
	Task    *Task     `json:"task,omitempty"`
	ID      string    `json:"id,omitempty"`
	Folder  string    `json:"folder,omitempty"`
	Folders []string  `json:"folders,omitempty"`
	State   TaskState `json:"state,omitempty"`
	Note    string    `json:"note,omitempty"`
	Sum     string    `json:"sum,omitempty"`
	Part    int       `json:"part,omitempty"`
	Total   int       `json:"total,omitempty"`
	Data    []byte    `json:"data,omitempty"`
}

type fleet struct {
	Name    string               `json:"name"`
	Laptops map[string]Laptop    `json:"laptops"`
	Folders []Folder             `json:"folders,omitempty"`
	Codes   []invite             `json:"codes,omitempty"`
	Seen    map[string]time.Time `json:"seen,omitempty"`
	Outbox  []parcel             `json:"outbox,omitempty"`
	errands
}

// errands are kept apart from the pairing: deleting chat history deletes them
// and leaves the laptops (lifecycle's "laptop-tasks").
type errands struct {
	Asked []Asked `json:"asked,omitempty"`
	Work  []Work  `json:"work,omitempty"`
}

type Laptops struct {
	directory string
	history   string
	secrets   keychain.Backend
	now       func() time.Time
}

func OpenLaptops(stateDir string, secrets keychain.Backend) (*Laptops, error) {
	if stateDir == "" {
		return nil, errors.New("laptops need a state directory")
	}
	root := filepath.Join(stateDir, names.Data(stateDir))
	l := &Laptops{directory: filepath.Join(root, "laptops"), history: filepath.Join(root, "laptop-tasks"), secrets: secrets, now: time.Now}
	return l, privatefs.MkdirAll(l.directory)
}

func (l *Laptops) load() (fleet, error) {
	saved := fleet{}
	for _, part := range []struct {
		path string
		into any
	}{{filepath.Join(l.directory, "laptops.json"), &saved}, {filepath.Join(l.history, "tasks.json"), &saved.errands}} {
		data, err := os.ReadFile(part.path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fleet{}, err
		}
		if err == nil && json.Unmarshal(data, part.into) != nil {
			return fleet{}, errors.New("the saved laptops could not be read")
		}
	}
	if saved.Laptops == nil {
		saved.Laptops = map[string]Laptop{}
	}
	if saved.Seen == nil {
		saved.Seen = map[string]time.Time{}
	}
	now := l.now()
	saved.Codes = slices.DeleteFunc(saved.Codes, func(i invite) bool { return !now.Before(i.Expires) })
	for i := range saved.Asked {
		asked := &saved.Asked[i]
		if asked.State == Looking && now.Sub(asked.Sent) > lookingLasts {
			asked.State, asked.Changed = Unanswered, now.UTC()
		} else if asked.State.Open() && now.Sub(asked.Changed) > letterLasts {
			asked.State, asked.Note, asked.Changed, asked.parts = Failed, "The other laptop has not been heard from for a week.", now.UTC(), parts{}
		}
	}
	saved.Asked = slices.DeleteFunc(saved.Asked, func(a Asked) bool { return !a.State.Open() && now.Sub(a.Changed) > 2*letterLasts })
	saved.Work = slices.DeleteFunc(saved.Work, func(w Work) bool { return now.Sub(w.Sent) > letterLasts })
	for id, at := range saved.Seen {
		if now.Sub(at) > 2*letterLasts {
			delete(saved.Seen, id)
		}
	}
	return saved, nil
}

func (l *Laptops) change(edit func(identity, *fleet) error) error {
	release, err := lockDirectory(l.directory)
	if err != nil {
		return err
	}
	defer release()
	me, err := loadIdentityAs(l.secrets, laptopKeyName, laptopContext)
	if err != nil {
		return err
	}
	saved, err := l.load()
	if err != nil {
		return err
	}
	if err := edit(me, &saved); err != nil {
		return err
	}
	tasks := saved.errands
	saved.errands = errands{}
	if err := write(l.history, "tasks.json", tasks); err != nil {
		return err
	}
	return write(l.directory, "laptops.json", saved)
}

func (l *Laptops) post(me identity, saved *fleet, to Keys, m message) error {
	m.ID, m.Sent = newID(), l.now().UTC()
	raw, err := me.seal(to, m)
	if err != nil {
		return err
	}
	if len(saved.Outbox) >= 400 {
		return errors.New("too many messages are waiting to be sent")
	}
	saved.Outbox = append(saved.Outbox, parcel{to.Address(), to.Mailbox(), raw})
	return nil
}

// checkNumber is shown on both laptops while they pair. Someone who got hold
// of the code and used it first shows a different number.
func checkNumber(secret, one, other string) string {
	if other < one {
		one, other = other, one
	}
	sum := sha256.Sum256([]byte("laptop check\x00" + secret + "\x00" + one + "\x00" + other))
	return fmt.Sprintf("%03d %03d", binary.BigEndian.Uint32(sum[:4])%1000, binary.BigEndian.Uint32(sum[4:8])%1000)
}

// PairingCode makes a code to type into the person's other laptop, good for
// one use within ten minutes.
func (l *Laptops) PairingCode(name string) (code string, err error) {
	if name, err = cleanName(name); err != nil {
		return "", err
	}
	err = l.change(func(me identity, saved *fleet) error {
		made := inviteCode{Keys: me.keys(), Name: name, Secret: newID(), Expires: l.now().Add(PairingLasts).UTC()}
		raw, err := json.Marshal(made)
		if err != nil {
			return err
		}
		saved.Name = name
		// A newer code replaces the last one.
		saved.Codes = []invite{{Hash: hashSecret(made.Secret), Expires: made.Expires}}
		code = laptopPre + base64.RawURLEncoding.EncodeToString(raw)
		return nil
	})
	return code, err
}

// UseCode pairs with the laptop that made the code, once it says yes there.
func (l *Laptops) UseCode(code, name string) (Laptop, error) {
	name, err := cleanName(name)
	if err != nil {
		return Laptop{}, err
	}
	var from inviteCode
	encoded, ok := strings.CutPrefix(strings.TrimSpace(code), laptopPre)
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if !ok || err != nil || len(raw) > 4096 || json.Unmarshal(raw, &from) != nil || !from.Keys.valid() || from.Secret == "" {
		return Laptop{}, errors.New("this is not a pairing code from one of your laptops")
	}
	if from.Name, err = cleanName(from.Name); err != nil {
		return Laptop{}, errors.New("this is not a pairing code from one of your laptops")
	}
	if !l.now().Before(from.Expires) {
		return Laptop{}, errors.New("this code has run out; make a new one on the other laptop")
	}
	laptop := Laptop{Name: from.Name, Keys: from.Keys, State: invited, Rule: Allow, Since: l.now().UTC()}
	err = l.change(func(me identity, saved *fleet) error {
		if laptop.ID() == me.keys().Address() {
			return errors.New("this code was made on this laptop; use it on the other one")
		}
		if saved.Laptops[laptop.ID()].State == Joined {
			return errors.New("these laptops are already paired")
		}
		if len(saved.Laptops) >= maxLaptops {
			return errors.New("too many laptops are paired; remove one first")
		}
		laptop.Check = checkNumber(from.Secret, me.keys().Address(), laptop.ID())
		saved.Name = name
		saved.Laptops[laptop.ID()] = laptop
		return l.post(me, saved, laptop.Keys, message{Kind: "hello", Secret: from.Secret, Name: name})
	})
	return laptop, err
}

func folderNames(folders []Folder) []string {
	var all []string
	for _, folder := range folders {
		all = append(all, folder.Name)
	}
	return all
}

// Confirm says yes to a laptop that used this one's code.
func (l *Laptops) Confirm(id string) error {
	return l.change(func(me identity, saved *fleet) error {
		laptop, ok := saved.Laptops[id]
		if !ok || laptop.State != Waiting {
			return errors.New("no laptop is waiting to be paired")
		}
		laptop.State, laptop.Check = Joined, ""
		saved.Laptops[id] = laptop
		return l.post(me, saved, laptop.Keys, message{Kind: "welcome", Name: saved.Name, Errand: &errand{Folders: folderNames(saved.Folders)}})
	})
}

// Remove ends the pairing here at once, with any task between the two, and
// tells the other laptop.
func (l *Laptops) Remove(id string) error {
	return l.change(func(me identity, saved *fleet) error {
		laptop, ok := saved.Laptops[id]
		if !ok {
			return errors.New("that laptop is not paired")
		}
		l.forget(saved, id)
		saved.Outbox = slices.DeleteFunc(saved.Outbox, func(p parcel) bool { return p.Friend == id })
		return l.post(me, saved, laptop.Keys, message{Kind: "bye"})
	})
}

func (l *Laptops) forget(saved *fleet, id string) {
	delete(saved.Laptops, id)
	saved.Work = slices.DeleteFunc(saved.Work, func(w Work) bool { return w.From == id })
	for i := range saved.Asked {
		if asked := &saved.Asked[i]; asked.Laptop == id && asked.State.Open() {
			asked.State, asked.Note, asked.Changed, asked.parts = Failed, "That laptop is no longer paired.", l.now().UTC(), parts{}
		}
	}
}

// SetRule chooses what happens when that laptop sends a task here.
func (l *Laptops) SetRule(id string, rule Rule) error {
	if rule != Allow && rule != Ask && rule != Never {
		return errors.New("choose to do its tasks, ask first, or never")
	}
	return l.change(func(_ identity, saved *fleet) error {
		laptop, ok := saved.Laptops[id]
		if !ok {
			return errors.New("that laptop is not paired")
		}
		laptop.Rule = rule
		saved.Laptops[id] = laptop
		return nil
	})
}

// SetFolders replaces the folders the person's other laptops may use here, and
// tells them the new names.
func (l *Laptops) SetFolders(folders []Folder) error {
	if len(folders) > maxFolders {
		return errors.New("share up to 30 folders")
	}
	seen := map[string]bool{}
	for i, folder := range folders {
		name, err := cleanName(folder.Name)
		if err != nil {
			return err
		}
		if seen[strings.ToLower(name)] {
			return fmt.Errorf("another shared folder is already called %q; use a different name", name)
		}
		seen[strings.ToLower(name)] = true
		if !filepath.IsAbs(folder.Path) || filepath.Clean(folder.Path) != folder.Path {
			return errors.New("choose a folder by its full path")
		}
		folders[i].Name = name
	}
	return l.change(func(me identity, saved *fleet) error {
		saved.Folders = folders
		for _, laptop := range saved.Laptops {
			if laptop.State == Joined {
				if err := l.post(me, saved, laptop.Keys, message{Kind: "here", Errand: &errand{Folders: folderNames(folders)}}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func findFolder(folders []Folder, name string) (Folder, bool) {
	at := slices.IndexFunc(folders, func(f Folder) bool { return strings.EqualFold(f.Name, name) })
	if at < 0 {
		return Folder{}, false
	}
	return folders[at], true
}

// Give hands a task to one laptop, or with no laptop named, to the first one
// awake that may do it and has the folder.
func (l *Laptops) Give(to, conversation string, task Task) (Asked, error) {
	task.Title, task.Folder = strings.TrimSpace(task.Title), strings.TrimSpace(task.Folder)
	if err := task.Validate(); err != nil {
		return Asked{}, err
	}
	now := l.now().UTC()
	asked := Asked{ID: newID(), Laptop: to, Conversation: conversation, Task: task, State: Looking, Sent: now, Changed: now}
	err := l.change(func(me identity, saved *fleet) error {
		open := 0
		for _, item := range saved.Asked {
			if item.State.Open() {
				open++
			}
		}
		if open >= maxOpenTasks {
			return errors.New("too many tasks are already out with your laptops")
		}
		has := func(laptop Laptop) bool {
			return laptop.State == Joined && (task.Folder == "" || slices.ContainsFunc(laptop.Folders, func(name string) bool { return strings.EqualFold(name, task.Folder) }))
		}
		if to != "" {
			laptop, ok := saved.Laptops[to]
			if !ok || laptop.State != Joined {
				return errors.New("that laptop is not paired")
			}
			if !has(laptop) {
				return fmt.Errorf("%s does not share a folder called %q", laptop.Name, task.Folder)
			}
			asked.State = Sent
			saved.Asked = append(saved.Asked, asked)
			return l.post(me, saved, laptop.Keys, message{Kind: "task", Errand: &errand{ID: asked.ID, Task: &task}})
		}
		offered := false
		for _, laptop := range saved.Laptops {
			if has(laptop) {
				offered = true
				if err := l.post(me, saved, laptop.Keys, message{Kind: "offer", Errand: &errand{ID: asked.ID, Folder: task.Folder}}); err != nil {
					return err
				}
			}
		}
		if !offered {
			return errors.New("none of your other laptops can take this: pair one, or share the folder there first")
		}
		saved.Asked = append(saved.Asked, asked)
		return nil
	})
	return asked, err
}

// Cancel stops waiting for a task and tells the laptop that has it.
func (l *Laptops) Cancel(id string) error {
	return l.change(func(me identity, saved *fleet) error {
		at := slices.IndexFunc(saved.Asked, func(a Asked) bool { return a.ID == id && a.State.Open() })
		if at < 0 {
			return errors.New("that task is not under way")
		}
		asked := &saved.Asked[at]
		// The person did this, so there is nothing to tell them later.
		asked.State, asked.Changed, asked.Told, asked.parts = Cancelled, l.now().UTC(), true, parts{}
		if laptop, ok := saved.Laptops[asked.Laptop]; ok {
			return l.post(me, saved, laptop.Keys, message{Kind: "cancel", Errand: &errand{ID: id}})
		}
		return nil
	})
}

// Told records that the person was told how a task ended, and drops its file,
// which the app has saved by then.
func (l *Laptops) Told(id string) error {
	return l.change(func(_ identity, saved *fleet) error {
		for i := range saved.Asked {
			if asked := &saved.Asked[i]; asked.ID == id && !asked.State.Open() {
				asked.Told = true
				if asked.Result != nil {
					asked.Result.File = nil
				}
			}
		}
		return nil
	})
}

// Allow lets a task that waits for the person begin.
func (l *Laptops) Allow(id string) error {
	return l.change(func(me identity, saved *fleet) error {
		at := slices.IndexFunc(saved.Work, func(w Work) bool { return w.ID == id && w.State == NeedsYes })
		if at < 0 {
			return errors.New("that task is no longer waiting")
		}
		saved.Work[at].State = Working
		return l.post(me, saved, saved.Laptops[saved.Work[at].From].Keys, message{Kind: "update", Errand: &errand{ID: id, State: Working}})
	})
}

func (l *Laptops) Decline(id string) error {
	return l.change(func(me identity, saved *fleet) error {
		at := slices.IndexFunc(saved.Work, func(w Work) bool { return w.ID == id && w.State == NeedsYes })
		if at < 0 {
			return errors.New("that task is no longer waiting")
		}
		from := saved.Laptops[saved.Work[at].From]
		saved.Work = slices.Delete(saved.Work, at, at+1)
		return l.post(me, saved, from.Keys, message{Kind: "update", Errand: &errand{ID: id, State: Declined}})
	})
}

// Finish sends a task's result back, once, in as many letters as it needs.
func (l *Laptops) Finish(id string, result Result) error {
	return l.change(func(me identity, saved *fleet) error {
		at := slices.IndexFunc(saved.Work, func(w Work) bool { return w.ID == id })
		if at < 0 {
			return nil // cancelled, or already sent
		}
		work := saved.Work[at]
		if err := result.validate(work.Task); err != nil {
			return err
		}
		raw, err := json.Marshal(result)
		if err != nil {
			return err
		}
		if len(raw) > maxResult {
			return errTooLong
		}
		sum := sha256.Sum256(raw)
		pieces := slices.Collect(slices.Chunk(raw, resultPart))
		for i, piece := range pieces {
			if err := l.post(me, saved, saved.Laptops[work.From].Keys, message{Kind: "result", Errand: &errand{ID: id, Part: i + 1, Total: len(pieces), Sum: hex.EncodeToString(sum[:]), Data: piece}}); err != nil {
				return err
			}
		}
		saved.Work = slices.Delete(saved.Work, at, at+1)
		return nil
	})
}

type LaptopsView struct {
	Name    string
	Laptops []Laptop
	Folders []Folder
	Asked   []Asked
	Work    []Work
	Pending int // letters not sent yet
	Codes   int // pairing codes that still work
}

// Paired counts the laptops a task can go to.
func (v LaptopsView) Paired() int {
	count := 0
	for _, laptop := range v.Laptops {
		if laptop.State == Joined {
			count++
		}
	}
	return count
}

func (v LaptopsView) LaptopName(id string) string {
	for _, laptop := range v.Laptops {
		if laptop.ID() == id {
			return laptop.Name
		}
	}
	return "another laptop"
}

// Active reports whether there is anyone to hear from or write to. Someone
// who paired nothing never contacts a relay.
func (v LaptopsView) Active() bool { return len(v.Laptops)+v.Pending+v.Codes > 0 }

// Busy reports whether an answer is expected soon, so letters are fetched
// more often. Public relays are free, so this ends after half an hour.
func (v LaptopsView) Busy(now time.Time) bool {
	return v.Pending+v.Codes > 0 ||
		slices.ContainsFunc(v.Asked, func(a Asked) bool { return a.State.Open() && now.Sub(a.Changed) < 30*time.Minute }) ||
		slices.ContainsFunc(v.Laptops, func(l Laptop) bool { return l.State != Joined && now.Sub(l.Since) < PairingLasts })
}

func (l *Laptops) View() (LaptopsView, error) {
	release, err := lockDirectory(l.directory)
	if err != nil {
		return LaptopsView{}, err
	}
	defer release()
	saved, err := l.load()
	view := LaptopsView{Name: saved.Name, Folders: saved.Folders, Asked: saved.Asked, Work: saved.Work, Pending: len(saved.Outbox), Codes: len(saved.Codes)}
	for _, laptop := range saved.Laptops {
		view.Laptops = append(view.Laptops, laptop)
	}
	slices.SortFunc(view.Laptops, func(x, y Laptop) int { return strings.Compare(x.Name+x.ID(), y.Name+y.ID()) })
	return view, err
}

// Nostr opens the laptops' own mailbox on relays, as Basket.Nostr does.
func (l *Laptops) Nostr(relays []string) (*Nostr, error) {
	return openNostr(relays, func(box *Nostr) error {
		return l.change(func(me identity, _ *fleet) error { box.key = me.post; return nil })
	})
}

// Deliver takes in waiting letters and sends what is in the outbox.
func (l *Laptops) Deliver(ctx context.Context, mailbox Mailbox) error {
	var address string
	if err := l.change(func(me identity, _ *fleet) error { address = me.keys().Mailbox(); return nil }); err != nil {
		return err
	}
	letters, err := mailbox.Waiting(ctx, address)
	if err != nil {
		return err
	}
	for _, letter := range letters {
		if err := l.change(func(me identity, saved *fleet) error { return l.take(me, saved, letter.Envelope) }); err != nil {
			return err
		}
		if err := mailbox.Remove(ctx, address, letter.ID); err != nil {
			return err
		}
	}
	return flush(ctx, mailbox, func(edit func(*[]parcel)) error {
		return l.change(func(_ identity, saved *fleet) error { edit(&saved.Outbox); return nil })
	})
}

// take handles one letter. As with friends, one that breaks a rule is dropped
// without a reply.
func (l *Laptops) take(me identity, saved *fleet, raw []byte) error {
	m, err := me.open(raw)
	if err != nil {
		return nil
	}
	now, id := l.now(), m.From.Address()
	if m.Sent.After(now.Add(clockSkew)) || now.Sub(m.Sent) > letterLasts {
		return nil
	}
	seen := id + ":" + m.ID
	if _, repeat := saved.Seen[seen]; repeat {
		return nil
	}
	laptop, known := saved.Laptops[id]
	if m.Kind == "hello" {
		name, err := cleanName(m.Name)
		at := slices.IndexFunc(saved.Codes, func(i invite) bool {
			return subtle.ConstantTimeCompare([]byte(i.Hash), []byte(hashSecret(m.Secret))) == 1
		})
		if err != nil || at < 0 || known && laptop.State == Joined || len(saved.Laptops) >= maxLaptops {
			return nil
		}
		saved.Codes = slices.Delete(saved.Codes, at, at+1)
		saved.Laptops[id] = Laptop{Name: name, Keys: m.From, State: Waiting, Rule: Allow, Since: now.UTC(), Heard: now.UTC(), Check: checkNumber(m.Secret, me.keys().Address(), id)}
		saved.Seen[seen] = now.UTC()
		return nil
	}
	if !known {
		return nil
	}
	if m.Kind == "bye" {
		l.forget(saved, id)
		saved.Seen[seen] = now.UTC()
		return nil
	}
	// Everything else names a task or a list of folders, and all but the
	// welcome need a finished pairing.
	if m.Errand == nil || laptop.State != Joined && (m.Kind != "welcome" || laptop.State != invited) {
		return nil
	}
	told := *m.Errand
	mine := slices.IndexFunc(saved.Asked, func(a Asked) bool {
		return a.ID == told.ID && a.State.Open() && (a.Laptop == id || a.Laptop == "" && m.Kind == "ready")
	})
	switch m.Kind {
	case "welcome", "here":
		if len(told.Folders) > maxFolders || slices.ContainsFunc(told.Folders, func(name string) bool { _, err := cleanName(name); return err != nil }) {
			return nil
		}
		laptop.Folders = told.Folders
		if m.Kind == "welcome" {
			laptop.State, laptop.Check = Joined, ""
			if err := l.post(me, saved, laptop.Keys, message{Kind: "here", Errand: &errand{Folders: folderNames(saved.Folders)}}); err != nil {
				return err
			}
		}
	case "offer":
		// Only a laptop that would start by itself puts its hand up.
		_, have := findFolder(saved.Folders, told.Folder)
		if laptop.Rule != Allow || told.Folder != "" && !have || told.ID == "" || now.Sub(m.Sent) > lookingLasts {
			return nil
		}
		if err := l.post(me, saved, laptop.Keys, message{Kind: "ready", Errand: &errand{ID: told.ID}}); err != nil {
			return err
		}
	case "ready":
		// The first to answer gets it. No one else is ever sent the task.
		if mine < 0 || saved.Asked[mine].State != Looking {
			return nil
		}
		asked := &saved.Asked[mine]
		asked.Laptop, asked.State, asked.Changed = id, Sent, now.UTC()
		if err := l.post(me, saved, laptop.Keys, message{Kind: "task", Errand: &errand{ID: asked.ID, Task: &asked.Task}}); err != nil {
			return err
		}
	case "task":
		if told.Task == nil || told.Task.Validate() != nil || told.ID == "" || len(told.ID) > 64 || strings.Trim(told.ID, "0123456789abcdef") != "" ||
			slices.ContainsFunc(saved.Work, func(w Work) bool { return w.ID == told.ID }) {
			return nil
		}
		laptop.Asked = slices.DeleteFunc(laptop.Asked, func(at time.Time) bool { return now.Sub(at) >= 24*time.Hour })
		answer := errand{ID: told.ID, State: Working}
		_, have := findFolder(saved.Folders, told.Task.Folder)
		switch {
		case laptop.Rule == Never:
			answer.State = Declined
		case told.Task.Folder != "" && !have:
			answer.State, answer.Note = Failed, "That folder is no longer shared there."
		case len(laptop.Asked) >= TasksPerDay || len(saved.Work) >= maxOpenTasks:
			answer.State, answer.Note = Failed, "That laptop already has as many tasks as it takes in a day."
		case laptop.Rule == Ask:
			answer.State = NeedsYes
		}
		if answer.State.Open() {
			laptop.Asked = append(laptop.Asked, now.UTC())
			saved.Work = append(saved.Work, Work{ID: told.ID, From: id, Task: *told.Task, State: answer.State, Sent: now.UTC()})
		}
		if err := l.post(me, saved, laptop.Keys, message{Kind: "update", Errand: &answer}); err != nil {
			return err
		}
	case "update":
		if mine < 0 || !slices.Contains([]TaskState{NeedsYes, Working, Declined, Failed}, told.State) || !cleanText(told.Note, 300) {
			return nil
		}
		asked := &saved.Asked[mine]
		// Letters can arrive out of order: work under way never goes back.
		if asked.State != Working || told.State != NeedsYes {
			asked.State, asked.Note, asked.Changed = told.State, told.Note, now.UTC()
		}
	case "cancel":
		saved.Work = slices.DeleteFunc(saved.Work, func(w Work) bool { return w.ID == told.ID && w.From == id })
	case "result":
		if mine < 0 || told.Total < 1 || told.Total > maxResult/resultPart+1 || told.Part < 1 || told.Part > told.Total || len(told.Data) == 0 || len(told.Data) > resultPart {
			return nil
		}
		asked := &saved.Asked[mine]
		if asked.Sum == "" {
			asked.parts = parts{Sum: told.Sum, Total: told.Total, Pieces: map[int][]byte{}}
		}
		if asked.Sum != told.Sum || asked.Total != told.Total {
			return nil
		}
		asked.Pieces[told.Part] = told.Data
		asked.Changed = now.UTC()
		if len(asked.Pieces) == asked.Total {
			var whole []byte
			for part := 1; part <= asked.Total; part++ {
				whole = append(whole, asked.Pieces[part]...)
			}
			sum := sha256.Sum256(whole)
			var result Result
			if hex.EncodeToString(sum[:]) != asked.Sum || json.Unmarshal(whole, &result) != nil || result.validate(asked.Task) != nil {
				asked.State, asked.Note = Failed, "The result came back damaged."
			} else {
				asked.State, asked.Note, asked.Result = Done, "", &result
				if result.Failed {
					asked.State = Failed
				}
			}
			asked.parts = parts{}
		}
	default:
		return nil
	}
	laptop.Heard = now.UTC()
	saved.Laptops[id] = laptop
	saved.Seen[seen] = now.UTC()
	return nil
}
