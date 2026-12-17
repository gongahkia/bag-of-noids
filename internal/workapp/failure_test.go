package workapp

import (
	"strings"
	"testing"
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
		"Detail:",
	} {
		if !strings.Contains(updated.(Model).messages[len(updated.(Model).messages)-1].text, expected) {
			t.Fatalf("failure explanation omitted %q:\n%s", expected, updated.(Model).messages[len(updated.(Model).messages)-1].text)
		}
	}
}

func TestProviderAuthenticationFailureSuggestsModelSetup(t *testing.T) {
	message := explainRunFailure("model turn 1: upstream returned status 401", ModelStatus{Provider: "openai", Model: "gpt-5.6"})
	for _, expected := range []string{"Model authentication failed", "openai/gpt-5.6", "open /model", "Detail:"} {
		if !strings.Contains(message, expected) {
			t.Fatalf("failure explanation omitted %q:\n%s", expected, message)
		}
	}
}

func TestRemovedProviderFailureSuggestsModelSetup(t *testing.T) {
	for _, detail := range []string{`unknown provider "codex"; choose one of: openai`, `provider "codex" has no direct Hot Cross Buns cloud configuration`} {
		message := explainRunFailure(detail, ModelStatus{Provider: "codex", Model: "gpt-5.6"})
		for _, expected := range []string{"no longer available", "open /model", "coding subscription", "cloud API key"} {
			if !strings.Contains(message, expected) {
				t.Fatalf("recovery omitted %q:\n%s", expected, message)
			}
		}
	}
}
