package basket

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/keychain"
)

func laptop(t *testing.T, c *clock) *Laptops {
	t.Helper()
	l, err := OpenLaptops(t.TempDir(), keychain.Directory(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	l.now = func() time.Time { return c.at }
	return l
}

func rounds(t *testing.T, box Mailbox, all ...*Laptops) {
	t.Helper()
	for range 3 {
		for _, l := range all {
			if err := l.Deliver(context.Background(), box); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func look(t *testing.T, l *Laptops) LaptopsView {
	t.Helper()
	v, err := l.View()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// pairLaptops returns what a calls b.
func pairLaptops(t *testing.T, box Mailbox, a, b *Laptops, aName, bName string) string {
	t.Helper()
	code, err := a.PairingCode(aName)
	ok(t, err)
	used, err := b.UseCode(code, bName)
	ok(t, err)
	rounds(t, box, b, a)
	for _, l := range look(t, a).Laptops {
		if l.State == Waiting {
			if l.Check == "" || l.Check != used.Check {
				t.Fatalf("the numbers differ: %q and %q", l.Check, used.Check)
			}
			ok(t, a.Confirm(l.ID()))
			rounds(t, box, a, b)
			return l.ID()
		}
	}
	t.Fatal("the code was not used")
	return ""
}

func TestLaptopDoesATaskAndSendsItBack(t *testing.T) {
	c, box := &clock{time.Now()}, &Memory{}
	home, work := laptop(t, c), laptop(t, c)
	id := pairLaptops(t, box, home, work, "Home", "Work")
	ok(t, work.SetFolders([]Folder{{"Reports", "/private/reports"}}))
	rounds(t, box, work, home)
	if got := look(t, home).Laptops[0].Folders; len(got) != 1 || got[0] != "Reports" {
		t.Fatalf("the folder's name did not arrive: %v", got)
	}
	data, _ := os.ReadFile(filepath.Join(home.directory, "laptops.json"))
	if bytes.Contains(data, []byte("/private/reports")) {
		t.Fatal("where the folder is left the laptop")
	}
	if _, err := home.Give(id, "chat", Task{Title: "Sum up", Prompt: "Sum up.", Folder: "Secrets"}); err == nil {
		t.Fatal("asked for a folder that is not shared")
	}
	asked, err := home.Give("", "chat", Task{Title: "Sum up", Prompt: "Sum up the reports.", Folder: "reports", File: "sum.csv"})
	ok(t, err)
	rounds(t, box, home, work)
	todo := look(t, work).Work
	if len(todo) != 1 || todo[0].State != Working || todo[0].Task.Prompt != "Sum up the reports." {
		t.Fatalf("the task did not arrive: %+v", todo)
	}
	if got := look(t, home).Asked[0]; got.State != Working || got.Laptop != id || got.Conversation != "chat" {
		t.Fatalf("%+v", got)
	}
	file := bytes.Repeat([]byte("a,b\n"), 30<<10)
	if work.Finish(asked.ID, Result{Text: "Done", File: &File{"other.csv", file}}) == nil {
		t.Fatal("sent a file nobody asked for")
	}
	ok(t, work.Finish(asked.ID, Result{Text: "All of it.", File: &File{"sum.csv", file}}))
	ok(t, work.Finish(asked.ID, Result{Text: "Again."}))
	rounds(t, box, work, home)
	got := look(t, home).Asked[0]
	if got.State != Done || got.Result == nil || got.Result.Text != "All of it." || !bytes.Equal(got.Result.File.Data, file) || got.Pieces != nil {
		t.Fatalf("%v %v", got.State, got.Note)
	}
	ok(t, home.Told(got.ID))
	if got := look(t, home).Asked[0]; !got.Told || got.Result.File != nil {
		t.Fatal("the file stayed after it was saved")
	}
	if len(look(t, work).Work) != 0 {
		t.Fatal("the finished task is still there")
	}
}

func TestOnlyOneLaptopTakesATask(t *testing.T) {
	c, box := &clock{time.Now()}, &Memory{}
	home, one, two, asleep := laptop(t, c), laptop(t, c), laptop(t, c), laptop(t, c)
	pairLaptops(t, box, home, one, "Home", "One")
	pairLaptops(t, box, home, two, "Home", "Two")
	pairLaptops(t, box, home, asleep, "Home", "Asleep")
	_, err := home.Give("", "", Task{Title: "Look it up", Prompt: "Look it up."})
	ok(t, err)
	rounds(t, box, home, one, two)
	if got := len(look(t, one).Work) + len(look(t, two).Work); got != 1 {
		t.Fatalf("%d laptops have the task", got)
	}
	// One that wakes later puts its hand up too late.
	rounds(t, box, asleep, home, asleep)
	if len(look(t, asleep).Work) != 0 {
		t.Fatal("a second laptop got the task")
	}
}

func TestNobodyAwakeForADay(t *testing.T) {
	c, box := &clock{time.Now()}, &Memory{}
	home, work := laptop(t, c), laptop(t, c)
	pairLaptops(t, box, home, work, "Home", "Work")
	_, err := home.Give("", "", Task{Title: "Look", Prompt: "Look."})
	ok(t, err)
	rounds(t, box, home)
	c.at = c.at.Add(25 * time.Hour)
	if got := look(t, home).Asked[0].State; got != Unanswered {
		t.Fatalf("still %s", got)
	}
	rounds(t, box, work, home)
	if len(look(t, work).Work) != 0 {
		t.Fatal("an old offer became work")
	}
}

func TestAskFirstNeverAndCancel(t *testing.T) {
	c, box := &clock{time.Now()}, &Memory{}
	home, work := laptop(t, c), laptop(t, c)
	id := pairLaptops(t, box, home, work, "Home", "Work")
	from := look(t, work).Laptops[0].ID()
	task := Task{Title: "Look", Prompt: "Look."}
	state := func() TaskState { all := look(t, home).Asked; return all[len(all)-1].State }

	ok(t, work.SetRule(from, Ask))
	first, err := home.Give(id, "", task)
	ok(t, err)
	rounds(t, box, home, work)
	if state() != NeedsYes || look(t, work).Work[0].State != NeedsYes {
		t.Fatal("it did not wait for a yes")
	}
	ok(t, work.Allow(first.ID))
	rounds(t, box, work, home)
	if state() != Working {
		t.Fatal(state())
	}
	ok(t, home.Cancel(first.ID))
	rounds(t, box, home, work)
	if len(look(t, work).Work) != 0 {
		t.Fatal("cancelling did not reach the other laptop")
	}
	second, err := home.Give(id, "", task)
	ok(t, err)
	rounds(t, box, home, work)
	ok(t, work.Decline(second.ID))
	rounds(t, box, work, home)
	if state() != Declined {
		t.Fatal(state())
	}
	ok(t, work.SetRule(from, Never))
	_, err = home.Give(id, "", task)
	ok(t, err)
	rounds(t, box, home, work)
	if state() != Declined || len(look(t, work).Work) != 0 {
		t.Fatal("a laptop that may never ask got something done")
	}
}

func TestAStolenCodeShowsAnotherNumberAndWorksOnce(t *testing.T) {
	c, box := &clock{time.Now()}, &Memory{}
	home, work, thief := laptop(t, c), laptop(t, c), laptop(t, c)
	code, err := home.PairingCode("Home")
	ok(t, err)
	_, err = thief.UseCode(code, "Work")
	ok(t, err)
	mine, err := work.UseCode(code, "Work")
	ok(t, err)
	rounds(t, box, thief, home, work)
	waiting := look(t, home).Laptops
	if len(waiting) != 1 || waiting[0].Check == mine.Check {
		t.Fatalf("the thief looks like the person's own laptop: %+v", waiting)
	}
	// Until the person says yes, it can do nothing.
	thiefHome := look(t, thief).Laptops[0].ID()
	if _, err := thief.Give(thiefHome, "", Task{Title: "x", Prompt: "x"}); err == nil {
		t.Fatal("gave a task before the yes")
	}
	c.at = c.at.Add(PairingLasts + time.Second)
	if _, err := laptop(t, c).UseCode(code, "Late"); err == nil {
		t.Fatal("an old code still works")
	}
}

func TestAFriendIsNeverALaptop(t *testing.T) {
	c, box := &clock{time.Now()}, &Memory{}
	home, friend := laptop(t, c), bag(t, c)
	invite, err := friend.Invite("Ben")
	ok(t, err)
	if _, err := home.UseCode(invite, "Home"); err == nil {
		t.Fatal("a friend's invite paired a laptop")
	}
	code, err := home.PairingCode("Home")
	ok(t, err)
	if _, err := friend.Accept(code, "Ben"); err == nil {
		t.Fatal("a pairing code joined a basket")
	}
	// Even signed with the very same keys, a friend's letter is not a laptop's.
	work := laptop(t, c)
	id := pairLaptops(t, box, home, work, "Home", "Work")
	ok(t, home.change(func(me identity, _ *fleet) error {
		other, err := loadIdentityAs(work.secrets, laptopKeyName, signContext)
		ok(t, err)
		raw, err := other.seal(me.keys(), message{ID: newID(), Kind: "task", Sent: c.at, Errand: &errand{ID: newID(), Task: &Task{Title: "x", Prompt: "x"}}})
		ok(t, err)
		return box.Send(context.Background(), me.keys().Mailbox(), raw)
	}))
	rounds(t, box, home)
	if len(look(t, home).Work) != 0 {
		t.Fatal("a friend's letter became work")
	}
	ok(t, home.Remove(id))
	rounds(t, box, home, work)
	if len(look(t, work).Laptops) != 0 {
		t.Fatal("the other laptop still thinks it is paired")
	}
}

func TestTasksAreChecked(t *testing.T) {
	for _, bad := range []Task{
		{}, {Title: "x"}, {Title: "a\nb", Prompt: "x"}, {Title: "x", Prompt: strings.Repeat("x", maxTaskText+1)},
		{Title: "x", Prompt: "x", File: "../x.md"}, {Title: "x", Prompt: "x", File: ".zshrc"}, {Title: "x", Prompt: "x", File: "noend"},
		{Title: "x", Prompt: "x\u202e"},
	} {
		if bad.Validate() == nil {
			t.Errorf("accepted %.60q", bad)
		}
	}
	c := &clock{time.Now()}
	l := laptop(t, c)
	for _, bad := range [][]Folder{{{"A", "relative"}}, {{"", "/a"}}, {{"A", "/a"}, {"a", "/b"}}, {{"A", "/a/../b"}}} {
		if l.SetFolders(bad) == nil {
			t.Errorf("accepted %v", bad)
		}
	}
	// The biggest task and result still fit their letters.
	box := &Memory{}
	other := laptop(t, c)
	id := pairLaptops(t, box, l, other, "One", "Two")
	asked, err := l.Give(id, "", Task{Title: "x", Prompt: strings.Repeat("x", maxTaskText), File: "x.bin"})
	ok(t, err)
	rounds(t, box, l, other)
	ok(t, other.Finish(asked.ID, Result{Text: strings.Repeat("x", MaxResultText), File: &File{"x.bin", make([]byte, MaxResultFile)}}))
	rounds(t, box, other, l)
	if got := look(t, l).Asked[0]; got.State != Done {
		t.Fatalf("%s %s", got.State, got.Note)
	}
}
