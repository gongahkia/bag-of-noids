package worksession

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Searching chats with their content also finds what was said in a chat's
// dialogue, not only titles, folders and work, and never shows a message
// that has since been deleted.
func TestCatalogSearchFindsDialogueAndHidesDeletedText(t *testing.T) {
	s, _ := Open(t.TempDir())
	plain, err := s.CreateChat(t.TempDir(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	talk, err := s.CreateChat(t.TempDir(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AdmitDialogue(plain.ID, "catalog-plain-message-0001", "Nothing about fruit here", json.RawMessage(`{}`), time.Now()); err != nil {
		t.Fatal(err)
	}
	turn, err := s.AdmitDialogue(talk.ID, "catalog-talk-message-00001", "Remind me to order the persimmon crates for the market stall on Friday", json.RawMessage(`{}`), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	search := func(text string) ConversationPage {
		t.Helper()
		page, err := s.PageConversations(ConversationQuery{Text: text, Scope: "all", Content: true})
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	page := search("persimmon crates")
	if len(page.Items) != 1 || page.Items[0].ID != talk.ID || page.Items[0].Match != "messages" {
		t.Fatalf("dialogue match: %+v", page.Items)
	}
	if !strings.Contains(page.Items[0].Snippet, "persimmon crates") {
		t.Fatalf("snippet should show the passage: %q", page.Items[0].Snippet)
	}
	// Words in any order, and a longer form of a word.
	if page := search("crate persimmon"); len(page.Items) != 1 || page.Items[0].ID != talk.ID {
		t.Fatalf("prefix words: %+v", page.Items)
	}
	if page := search("persimmon pineapple"); len(page.Items) != 0 {
		t.Fatalf("every word must match: %+v", page.Items)
	}
	// Without content, only titles and folders are searched.
	if page, err := s.PageConversations(ConversationQuery{Text: "persimmon", Scope: "all"}); err != nil || len(page.Items) != 0 {
		t.Fatalf("title-only search found dialogue: %+v %v", page.Items, err)
	}
	// A deleted message is not shown even while the index still has it.
	if err := os.Remove(filepath.Join(s.root, talk.ID, "dialogue", dialogueFilename(turn))); err != nil {
		t.Fatal(err)
	}
	if page := search("persimmon"); len(page.Items) != 0 {
		t.Fatalf("deleted dialogue shown: %+v", page.Items)
	}
}

func TestCatalogHistoryExpressionQuotesEveryWord(t *testing.T) {
	for in, want := range map[string]string{
		"invoice":             `"invoice"*`,
		`say "hi" now`:        `"say"* AND "hi"* AND "now"*`,
		"a-b c":               `"a"* AND "b"* AND "c"*`,
		"--":                  ``,
		"1 2 3 4 5 6 7 8 9 0": `"1"* AND "2"* AND "3"* AND "4"* AND "5"* AND "6"* AND "7"* AND "8"*`,
	} {
		if got := catalogHistoryExpression(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
