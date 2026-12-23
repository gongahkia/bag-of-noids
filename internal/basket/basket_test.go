package basket

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/keychain"
)

type clock struct{ at time.Time }

func bun(t *testing.T, c *clock) *Basket {
	t.Helper()
	b, err := Open(t.TempDir(), keychain.Directory(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	b.now = func() time.Time { return c.at }
	return b
}

func deliver(t *testing.T, box Mailbox, free Answerer, buns ...*Basket) {
	t.Helper()
	for _, b := range buns {
		if err := b.Deliver(context.Background(), box, free); err != nil {
			t.Fatal(err)
		}
	}
}

func view(t *testing.T, b *Basket) View {
	t.Helper()
	v, err := b.View()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// pair puts two buns in one basket and returns each one's ID for the other.
func pair(t *testing.T, box Mailbox, a, b *Basket) (bForA, aForB string) {
	t.Helper()
	code, err := a.Invite("Ana")
	if err != nil {
		t.Fatal(err)
	}
	ana, err := b.Accept(code, "Ben")
	if err != nil {
		t.Fatal(err)
	}
	deliver(t, box, nil, b, a)
	waitingFriends := view(t, a).Friends
	if len(waitingFriends) != 1 || waitingFriends[0].State != Waiting || waitingFriends[0].Name != "Ben" {
		t.Fatalf("the invite was not used: %+v", waitingFriends)
	}
	if _, err := b.Send(ana.ID(), Request{Kind: Question, Text: "Hi"}); err == nil {
		t.Fatal("asked before both people agreed")
	}
	if err := a.Confirm(waitingFriends[0].ID()); err != nil {
		t.Fatal(err)
	}
	deliver(t, box, nil, a, b)
	if got := view(t, b).Friends[0]; got.State != Joined {
		t.Fatalf("the yes did not arrive: %+v", got)
	}
	return waitingFriends[0].ID(), ana.ID()
}

func mailboxOf(t *testing.T, b *Basket, id string) string {
	t.Helper()
	for _, friend := range view(t, b).Friends {
		if friend.ID() == id {
			return friend.Keys.Mailbox()
		}
	}
	t.Fatal("no such friend")
	return ""
}

func TestQuestionWaitsForThePersonAndIsAnsweredOnce(t *testing.T) {
	c, box := &clock{time.Now()}, &Memory{}
	a, b := bun(t, c), bun(t, c)
	_, ana := pair(t, box, a, b)
	if _, err := b.Send(ana, Request{Kind: Question, Text: "Which cafe did you like?"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, box, nil, b, a)
	asked := view(t, a).Incoming
	if len(asked) != 1 || view(t, b).Outgoing[0].Reply != nil {
		t.Fatalf("the question did not wait: %+v", asked)
	}
	if err := a.Answer(asked[0].ID, Response{Text: "The one by the river"}); err != nil {
		t.Fatal(err)
	}
	if a.Answer(asked[0].ID, Response{Text: "Again"}) == nil {
		t.Fatal("answered twice")
	}
	deliver(t, box, nil, a, b, a)
	if reply := view(t, b).Outgoing[0].Reply; reply == nil || reply.Text != "The one by the river" {
		t.Fatalf("the answer did not arrive: %+v", reply)
	}
	if len(view(t, a).Incoming) != 0 || len(box.letters[mailboxOf(t, b, ana)]) != 0 {
		t.Fatal("an answer led to another message")
	}
}

func TestFreeTimeIsAnsweredOnlyWhenAllowedAndShowsTimesOnly(t *testing.T) {
	c, box := &clock{time.Now().UTC().Truncate(time.Hour)}, &Memory{}
	a, b := bun(t, c), bun(t, c)
	ben, ana := pair(t, box, a, b)
	free := func(_ context.Context, r Request) (Response, error) {
		start := r.Start
		return Response{Busy: []Period{{start.Add(2 * time.Hour), start.Add(3 * time.Hour)}, {start.Add(-time.Hour), start.Add(time.Hour)}, {start.Add(3 * time.Hour), start.Add(4 * time.Hour)}}}, nil
	}
	if err := a.SetRule(ben, FreeBusy, Ask); err != nil {
		t.Fatal(err)
	}
	request := Request{Kind: FreeBusy, Start: c.at.Add(time.Hour), End: c.at.Add(9 * time.Hour)}
	if _, err := b.Send(ana, request); err != nil {
		t.Fatal(err)
	}
	deliver(t, box, free, b, a, b)
	if view(t, b).Outgoing[0].Reply != nil {
		t.Fatal("free time was shared although the person wants to be asked")
	}
	if a.SetRule(ben, Question, Allow) == nil {
		t.Fatal("questions could be answered without the person")
	}
	if err := a.SetRule(ben, FreeBusy, Allow); err != nil {
		t.Fatal(err)
	}
	deliver(t, box, free, a, b)
	reply := view(t, b).Outgoing[0].Reply
	if reply == nil || len(reply.Busy) != 2 || !reply.Busy[0].Start.Equal(request.Start) || !reply.Busy[1].End.Equal(request.Start.Add(4*time.Hour)) {
		t.Fatalf("times were not clipped and joined: %+v", reply)
	}
	if err := a.SetRule(ben, FreeBusy, Never); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Send(ana, request); err != nil {
		t.Fatal(err)
	}
	deliver(t, box, free, b, a, b)
	if reply := view(t, b).Outgoing[1].Reply; reply == nil || !reply.Declined {
		t.Fatalf("a refusal did not arrive: %+v", reply)
	}
}

func TestInviteWorksOnceAndRunsOut(t *testing.T) {
	c, box := &clock{time.Now()}, &Memory{}
	a, b, other := bun(t, c), bun(t, c), bun(t, c)
	code, err := a.Invite("Ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Accept(code, "Ana"); err == nil {
		t.Fatal("joined its own basket")
	}
	for _, guest := range []*Basket{b, other} {
		if _, err := guest.Accept(code, "Guest"); err != nil {
			t.Fatal(err)
		}
		deliver(t, box, nil, guest, a)
	}
	if friends := view(t, a).Friends; len(friends) != 1 {
		t.Fatalf("one invite let in %d", len(friends))
	}
	late, err := a.Invite("Ana")
	if err != nil {
		t.Fatal(err)
	}
	c.at = c.at.Add(InviteLasts)
	if _, err := other.Accept(late, "Guest"); err == nil {
		t.Fatal("an old invite still works")
	}
}

func TestMailboxCannotReadChangeRepeatOrRedirectLetters(t *testing.T) {
	c, box := &clock{time.Now()}, &Memory{}
	a, b := bun(t, c), bun(t, c)
	_, ana := pair(t, box, a, b)
	if _, err := b.Send(ana, Request{Kind: Question, Text: "private words"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, box, nil, b)
	letter := box.letters[mailboxOf(t, b, ana)][0].Envelope
	if bytes.Contains(letter, []byte("private")) || bytes.Contains(letter, []byte("Ben")) {
		t.Fatal("the mailbox can read a letter")
	}
	changed := bytes.Replace(letter, []byte(`"data":"`), []byte(`"data":"AAAA`), 1)
	_ = box.Send(context.Background(), mailboxOf(t, b, ana), changed)
	_ = box.Send(context.Background(), mailboxOf(t, b, ana), letter)
	deliver(t, box, nil, a, a)
	if got := view(t, a).Incoming; len(got) != 1 {
		t.Fatalf("a changed or repeated letter counted: %d", len(got))
	}
	stranger := bun(t, c)
	deliver(t, box, nil, stranger)
	if err := stranger.change(func(me identity, saved *book) error {
		if _, err := me.open(letter); err == nil {
			t.Error("another bun opened the letter")
		}
		return stranger.post(me, saved, view(t, b).Friends[0].Keys, message{Kind: "ask", Request: &Request{Kind: Question, Text: "Hello"}})
	}); err != nil {
		t.Fatal(err)
	}
	deliver(t, box, nil, stranger, a)
	if got := view(t, a).Incoming; len(got) != 1 {
		t.Fatal("a stranger could ask")
	}
}

func TestDailyLimitAndRemoval(t *testing.T) {
	c, box := &clock{time.Now()}, &Memory{}
	a, b := bun(t, c), bun(t, c)
	ben, ana := pair(t, box, a, b)
	if err := a.SetRule(ben, Question, Never); err != nil {
		t.Fatal(err)
	}
	for range AsksPerDay + 5 {
		if _, err := b.Send(ana, Request{Kind: Question, Text: "Again?"}); err != nil {
			t.Fatal(err)
		}
	}
	deliver(t, box, nil, b, a, b)
	answered := 0
	for _, item := range view(t, b).Outgoing {
		if item.Reply != nil {
			answered++
		}
	}
	if answered != AsksPerDay {
		t.Fatalf("answered %d asks in a day", answered)
	}
	if err := a.Remove(ben); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Send(ana, Request{Kind: Question, Text: "Still there?"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, box, nil, b, a, b)
	if len(view(t, a).Friends) != 0 || len(view(t, a).Incoming) != 0 || len(view(t, b).Friends) != 0 {
		t.Fatal("someone removed is still in the basket")
	}
}

func TestDefaultsShareLittleAndPlansWaitForThePerson(t *testing.T) {
	c, box := &clock{time.Now().UTC().Truncate(time.Hour)}, &Memory{}
	a, b := bun(t, c), bun(t, c)
	ben, ana := pair(t, box, a, b)
	answer := func(_ context.Context, r Request) (Response, error) {
		switch r.Kind {
		case Setup:
			return Response{Setup: []Fact{{"Theme", "light"}}}, nil
		case Plans:
			return Response{Events: []Event{{"Dinner", r.Start.Add(-time.Hour), r.Start.Add(time.Hour)}}}, nil
		}
		return Response{}, nil
	}
	end := c.at.Add(5 * time.Hour)
	for _, request := range []Request{{Kind: Setup}, {Kind: FreeBusy, Start: c.at, End: end}, {Kind: Plans, Start: c.at, End: end}} {
		if _, err := b.Send(ana, request); err != nil {
			t.Fatal(err)
		}
	}
	deliver(t, box, answer, b, a, b)
	got := view(t, b).Outgoing
	if got[0].Reply == nil || got[0].Reply.Setup[0].Value != "light" || got[1].Reply == nil || got[2].Reply != nil {
		t.Fatalf("wrong defaults: %+v", got)
	}
	if err := a.SetRule(ben, Plans, Allow); err != nil {
		t.Fatal(err)
	}
	deliver(t, box, answer, a, b)
	if reply := view(t, b).Outgoing[2].Reply; reply == nil || reply.Events[0].Title != "Dinner" || !reply.Events[0].Start.Equal(c.at) {
		t.Fatalf("allowed plans were not shared: %+v", reply)
	}
}

func TestDeletingQuestionsKeepsTheFriends(t *testing.T) {
	c, box := &clock{time.Now().UTC()}, &Memory{}
	a, b := bun(t, c), bun(t, c)
	_, ana := pair(t, box, a, b)
	if _, err := b.Send(ana, Request{Kind: Question, Text: "Lunch?"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, box, nil, b, a)
	if len(view(t, a).Incoming) != 1 || len(view(t, b).Outgoing) != 1 {
		t.Fatal("the question was not saved")
	}
	for _, one := range []*Basket{a, b} {
		if err := os.RemoveAll(one.history); err != nil {
			t.Fatal(err)
		}
		if got := view(t, one); len(got.Friends) != 1 || len(got.Incoming)+len(got.Outgoing) != 0 {
			t.Fatalf("deleting history left %+v", got)
		}
	}
}
