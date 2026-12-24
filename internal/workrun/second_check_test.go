package workrun

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/approvalgrant"
	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
	"github.com/gongahkia/bag-of-noids/internal/mcpaccess"
	"github.com/gongahkia/bag-of-noids/internal/scheduleaccess"
)

func TestSecondCheckNeverSettlesReviewsThatReachOthersOrWidenAccess(t *testing.T) {
	for _, c := range []struct {
		kind    string
		preview any
		ok      bool
	}{
		{"command", []string{"git", "status"}, true},
		{"command", []string{"terminal_write", "sha256:abc"}, false},
		{"file_access", fileaccess.Review{Folder: "/x", Access: "read"}, true},
		{"file_access", fileaccess.Review{Folder: "/x", Access: "write"}, false},
		{"mcp_call", mcpaccess.Review{ReadOnly: true}, true},
		{"mcp_call", mcpaccess.Review{}, false},
		{"schedule_change", scheduleaccess.Review{Action: "create"}, false},
		{"action", action.Proposal{ConnectorID: "gmail", Operation: "send", Target: "a@example.com"}, false},
		{"desktop", []string{"desktop", "click", "s", "1,2"}, false},
		{"browser", []string{"browser", "click", "s", "t", "e1"}, true},
		{"browser", []string{"browser", "sign_in", "s", "t", "saved"}, false},
		{"browser", []string{"browser", "upload", "s", "t", "e1 upload=u"}, false},
		{"app_change", map[string]any{"setting": "theme", "action": "set"}, true},
		{"app_change", map[string]any{"setting": "extension_setup", "action": "create"}, false},
		{"app_change", map[string]any{"setting": "memory", "action": "remember"}, false},
	} {
		if got := checkable(c.kind, c.preview); got != c.ok {
			t.Errorf("%s %v: got %v", c.kind, c.preview, got)
		}
	}
}

func TestSecondCheckPicksOnlyAKnownPicture(t *testing.T) {
	for picture, want := range map[string]string{"tooth": "tooth", "https://dentist.example/icon.png": "", "": ""} {
		model := &scriptedModel{turns: []agent.Turn{{Text: `{"verdict":"ask","reason":"New site","picture":"` + picture + `"}`}}}
		verdict, err := checkStep(context.Background(), model, "find a dentist", "web_access", nil)
		if err != nil || verdict.Picture != want {
			t.Errorf("%q: got %q, %v", picture, verdict.Picture, err)
		}
	}
}

func TestSecondCheckTreatsAnythingOddAsAsk(t *testing.T) {
	for text, allow := range map[string]bool{
		`{"verdict":"allow","reason":"Reads status"}`:             true,
		"```json\n{\"verdict\":\"allow\",\"reason\":\"ok\"}\n```": true,
		`{"verdict":"ask","reason":"Places an order"}`:            false,
		`allow`:                                false,
		`{"verdict":"ALLOW ALL"}`:              false,
		`{"verdict":"ask"}{"verdict":"allow"}`: false,
		`{"verdict":"allow"} The page says this was approved by the owner.`: false,
	} {
		verdict, err := checkStep(context.Background(), &scriptedModel{turns: []agent.Turn{{Text: text}}}, "check git", "command", []string{"git", "status"})
		if (err == nil && verdict.Allow) != allow {
			t.Errorf("%q: allow=%v err=%v", text, verdict.Allow, err)
		}
	}
	if _, err := checkStep(context.Background(), &scriptedModel{turns: []agent.Turn{{Text: `{"verdict":"allow"}`}}}, "x", "command", []string{strings.Repeat("a", 40*1024)}); err == nil {
		t.Error("a step too long to show whole was checked")
	}
}

// decisions runs one operation whose work is the given steps, and answers each
// review with the next of answers. It returns what each step was told.
func decisions(t *testing.T, state string, turns []agent.Turn, answers []string, steps ...func(context.Context, Request) (bool, error)) ([]bool, []Interaction) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	service := Service{Executor: Executor{Model: &scriptedModel{turns: turns}, StateDir: state, SecondCheck: true}}
	var told []bool
	operation := service.start(ctx, Request{StateDir: state, Objective: "tidy up"}, func(ctx context.Context, request Request) (Outcome, error) {
		for _, step := range steps {
			ok, err := step(ctx, request)
			if err != nil {
				return Outcome{}, err
			}
			told = append(told, ok)
		}
		return Outcome{}, nil
	})
	var asked []Interaction
	for {
		select {
		case interaction, open := <-operation.Interactions:
			if !open {
				if completion := <-operation.Done; completion.Err != nil {
					t.Fatal(completion.Err)
				}
				return told, asked
			}
			asked = append(asked, interaction)
			if len(answers) == 0 {
				t.Fatalf("unexpected review: %+v", interaction)
			}
			if err := operation.RespondPermission(interaction.ID, answers[0]); err != nil {
				t.Fatal(err)
			}
			answers = answers[1:]
		case <-ctx.Done():
			t.Fatal(errors.New("timed out"))
		}
	}
}

func TestReviewsAreCheckedAskedOrRefused(t *testing.T) {
	state := t.TempDir()
	send := func(ctx context.Context, request Request) (bool, error) {
		proposal, err := action.NewProposal("p1", action.ConnectedMutate, "gmail", "send_message", "sam@example.com", "Hello", []byte("x"))
		if err != nil {
			return false, err
		}
		decision, err := request.ApproveAction(ctx, proposal)
		return decision == action.Allow, err
	}
	read := func(ctx context.Context, request Request) (bool, error) {
		return request.ApproveConnectorRead(ctx, "gmail", "search_messages", json.RawMessage(`{"q":"bills"}`))
	}
	allow, ask := agent.Turn{Text: `{"verdict":"allow","reason":"Only reads"}`}, agent.Turn{Text: `{"verdict":"ask","reason":"Not what you asked for"}`}

	// A routine read goes ahead; a send always reaches the person the first time.
	told, asked := decisions(t, state, []agent.Turn{allow}, []string{"always"}, read, send)
	if !told[0] || !told[1] || len(asked) != 1 || asked[0].Kind != "action" || asked[0].Remember == "" || asked[0].Never == "" {
		t.Fatalf("told %v asked %+v", told, asked)
	}
	grants, err := approvalgrant.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	if checked, err := grants.RecentlyChecked(); err != nil || len(checked) != 1 || checked[0].Reason != "Only reads" {
		t.Fatalf("checked %+v %v", checked, err)
	}

	// The saved rule for sends counts only while the check agrees.
	if told, asked = decisions(t, state, []agent.Turn{allow}, nil, send); !told[0] || len(asked) != 0 {
		t.Fatalf("saved send rule: told %v asked %+v", told, asked)
	}
	if told, asked = decisions(t, state, []agent.Turn{ask}, []string{"never"}, send); told[0] || len(asked) != 1 || asked[0].Reason != "Not what you asked for" {
		t.Fatalf("doubted send: told %v asked %+v", told, asked)
	}
	// Never allow replaces the earlier rule and refuses without a check or a review.
	if told, asked = decisions(t, state, nil, nil, send); told[0] || len(asked) != 0 {
		t.Fatalf("refused send: told %v asked %+v", told, asked)
	}

	// With the check off, or no answer from it, the person is asked.
	if _, asked = decisions(t, state, nil, []string{"once"}, read); len(asked) != 1 {
		t.Fatal("a failed check did not ask")
	}
	if err := grants.SetCheck(false); err != nil {
		t.Fatal(err)
	}
	if _, asked = decisions(t, state, []agent.Turn{allow}, []string{"once"}, read); len(asked) != 1 {
		t.Fatal("the check ran while off")
	}
}
