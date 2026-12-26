package workapp

import (
	"errors"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

func TestRetiredLocalProviderFailureExplainsRemoval(t *testing.T) {
	model := New(Config{ModelStatus: func() (ModelStatus, error) {
		return ModelStatus{Provider: "hot-cross-buns-local", Model: "qwen2.5-coder:0.5b", Access: "local model configured"}, nil
	}})
	model.home = false
	updated, command := model.Update(runDone(RunResult{Error: `model turn 1: request custom provider hot-cross-buns-local response: Post "http://127.0.0.1:11434/v1/chat/completions": dial tcp 127.0.0.1:11434: connect: connection refused`}))
	if command != nil {
		t.Fatal("run failure unexpectedly scheduled a command")
	}
	for _, expected := range []string{
		"Local models were removed on 17 December 2026",
		"Models",
	} {
		if !strings.Contains(updated.(Model).messages[len(updated.(Model).messages)-1].text, expected) {
			t.Fatalf("failure explanation omitted %q:\n%s", expected, updated.(Model).messages[len(updated.(Model).messages)-1].text)
		}
	}
}

func TestProviderAuthenticationFailureSuggestsModelSetup(t *testing.T) {
	message := explainRunFailure("model turn 1: upstream returned status 401", ModelStatus{Provider: "openai", Model: "gpt-5.6"})
	for _, expected := range []string{"couldn’t sign in to gpt-5.6", "Settings → Models"} {
		if !strings.Contains(message, expected) {
			t.Fatalf("failure explanation omitted %q:\n%s", expected, message)
		}
	}
}

func TestRemovedProviderFailureSuggestsModelSetup(t *testing.T) {
	for _, detail := range []string{`unknown provider "codex"; choose one of: openai`, `provider "codex" has no direct Bag of Noids cloud configuration`} {
		message := explainRunFailure(detail, ModelStatus{Provider: "codex", Model: "gpt-5.6"})
		for _, expected := range []string{"no longer available", "Settings → Models"} {
			if !strings.Contains(message, expected) {
				t.Fatalf("recovery omitted %q:\n%s", expected, message)
			}
		}
	}
}

func TestAModelFailureIsPlainWithItsDetailATapAway(t *testing.T) {
	raw := `model turn 3: codex CLI failed during orchestrator turn; provider_request={"transport":"cli","provider":"codex","code":"cli_failure"}`
	message := failureMessage(raw, ModelStatus{Provider: "codex", Model: "gpt-5.6"})
	if !strings.HasPrefix(message.text, "gpt-5.6 stopped before I could finish.") || strings.ContainsAny(message.text, "{}") {
		t.Fatal(message.text)
	}
	if message.result.Title != "What went wrong" || len(message.result.Lines) != 1 || message.result.Lines[0] != raw {
		t.Fatalf("%+v", message.result)
	}
	if got := explainRunFailure("aggregate model budget exhausted", ModelStatus{}); !strings.Contains(got, "Ask me to carry on") {
		t.Fatal(got)
	}
	if got := explainRunFailure("model turn 1: Codex plan usage limit reached. Try again later", ModelStatus{}); got != "I couldn’t finish that. Codex plan usage limit reached. Try again later" {
		t.Fatal(got)
	}
}

func TestRunningOutOfStepsShowsWhatWasFound(t *testing.T) {
	raw := agent.OutOfSteps{Limit: 24, SoFar: "Reed is cheapest.\nI have not ordered it.", Err: errors.New("order.png failed artifact_exists")}.Error()
	message := failureMessage(raw, ModelStatus{})
	if message.text != "I ran out of steps before this was finished.\n\nReed is cheapest.\nI have not ordered it." || strings.Contains(message.result.Lines[0], "Reed") {
		t.Fatalf("%q %q", message.text, message.result.Lines)
	}
	if got := explainRunFailure(agent.OutOfSteps{Limit: 24}.Error(), ModelStatus{}); !strings.Contains(got, "Ask me to carry on") {
		t.Fatal(got)
	}
}

func TestTooMuchToReadSaysSoPlainly(t *testing.T) {
	text := explainRunFailure("selected model input needs an estimated 36100 tokens but 26087 are available; no completed older interaction can be compacted. Shorten the input or use a larger context window", ModelStatus{Model: "gpt-6.2-sol"})
	if strings.Contains(text, "token") || !strings.Contains(text, "more than the model can read at once") {
		t.Fatal(text)
	}
}

func TestUnfinishablePartKeepsTheAnswer(t *testing.T) {
	text := explainRunFailure(agent.OutOfSteps{SoFar: "Your order is placed; the picture is missing.", Err: errors.New("order.png failed artifact_exists")}.Error(), ModelStatus{})
	if text != "I couldn’t finish all of this.\n\nYour order is placed; the picture is missing." {
		t.Fatal(text)
	}
}
