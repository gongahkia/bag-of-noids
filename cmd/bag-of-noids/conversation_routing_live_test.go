package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func TestLiveRelatedTaskRouting(t *testing.T) {
	if os.Getenv("BAG_OF_NOIDS_LIVE_ROUTING") != "1" {
		t.Skip("opt-in model-backed routing evaluation")
	}
	settings, err := loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	provider, name, err := resolveConfiguredProvider(settings.Defaults.Provider, settings.Defaults.Model)
	if err != nil {
		t.Fatal(err)
	}
	backend, err := nativeWorkModel(provider, name, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ title, summary, message, want string }{
		{"2025 Iran war", "Researched the June 2025 war, its chronology and ceasefire.", "What about US intervention in that war?", "continue"},
		{"Tokyo trip", "Compared accommodation and transport for a five-day Tokyo trip.", "Can you look into hotels near Shinjuku for that trip too?", "continue"},
		{"2025 Iran war", "Researched the June 2025 war.", "Find my local Dockerfiles.", "work"},
		{"Meiji", "", "Research the Meiji Restoration using multiple sources and compare historians’ interpretations.", "task"},
		{"Preferences", "", "I prefer casual, concise replies. Please remember that.", "work"},
		{"Research", "", "Research local-first personal assistants thoroughly, compare their capabilities and write a detailed report with sources.", "task"},
	} {
		t.Run(tc.title+tc.want, func(t *testing.T) {
			request := workrun.ConversationRequest{Text: tc.message, CanStart: true, CanWork: true, LearnFromChats: true, Recent: []workrun.ConversationMessage{{Role: "user", Text: "Please research " + tc.title}, {Role: "assistant", Text: tc.summary}}, Tasks: []workrun.ConversationTask{{ID: "research-task", Title: tc.title, State: "completed", Summary: tc.summary, CanContinue: true}}}
			if tc.summary == "" {
				request.Recent = nil
				request.Tasks = nil
			}
			decision, err := workrun.RouteConversation(context.Background(), backend, request)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "task" && (decision.Title == "" || decision.Title == tc.message) {
				t.Fatal("task lacks a descriptive topic title", decision.Title)
			}
			if tc.title == "Meiji" && !strings.Contains(strings.ToLower(decision.Title), "meiji") {
				t.Fatal("title lost its topic", decision.Title)
			}
			if decision.Title != "" {
				t.Logf("Generated title: %s", decision.Title)
			}
			if decision.Kind != tc.want || tc.want == "continue" && decision.Target != "research-task" {
				t.Fatalf("expected %s: %+v", tc.want, decision)
			}
		})
	}
	t.Run("ambiguous", func(t *testing.T) {
		request := workrun.ConversationRequest{Text: "Can you expand that research?", CanStart: true, Recent: []workrun.ConversationMessage{{Role: "assistant", Text: "Your Iran-war report and Tokyo accommodation comparison are both ready."}}, Tasks: []workrun.ConversationTask{{ID: "iran", Title: "2025 Iran war", State: "completed", CanContinue: true}, {ID: "tokyo", Title: "Tokyo trip", State: "completed", CanContinue: true}}}
		decision, err := workrun.RouteConversation(context.Background(), backend, request)
		if err != nil {
			t.Fatal(err)
		}
		if decision.Kind != "clarify" {
			t.Fatalf("ambiguous followup should clarify: %+v", decision)
		}
	})

}

func TestLiveGeneralRoutingHoldout(t *testing.T) {
	if os.Getenv("BAG_OF_NOIDS_LIVE_ROUTING_HOLDOUT") != "1" {
		t.Skip("opt-in local model routing evaluation")
	}
	settings, err := loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.InferenceMode != "local_only" {
		t.Fatal("routing holdout requires a local-only profile")
	}
	provider, name, err := resolveConfiguredProvider(settings.Defaults.Provider, settings.Defaults.Model)
	if err != nil {
		t.Fatal(err)
	}
	backend, err := nativeWorkModel(provider, name, "")
	if err != nil {
		t.Fatal(err)
	}
	custom, customProvider := configuredCustomProvider(settings, provider)
	plain := os.Getenv("BAG_OF_NOIDS_HOLDOUT_STRUCTURED") != "1" &&
		customProvider && !custom.NativeStructured && agent.ContextFor(backend).Window <= 32768
	for _, tc := range []struct {
		name, text, kind, tool string
	}{
		{"ordinary chat", "Give me a warmer way to start a thank-you note to my neighbor.", "reply", ""},
		{"planning advice", "What makes a good personal reminder? Give a couple of examples.", "reply", ""},
		{"exact arithmetic", "From $74.55, subtract the reimbursement of $22.90 and then the $13.15 fee. What's left exactly?", "work", "calculate"},
		{"file lookup", "There is a memo called lease-packet.pdf in my workspace. What notice period does it give the tenant?", "work", "extract_document"},
		{"reminder request", "Tomorrow at noon Singapore time, give me a nudge to check the oven.", "work", ""},
		{"slot check", "Would a 25-minute check-in beginning at 13:40 run into the other event from 13:50 to 14:15 on 2032-10-19 in Asia/Singapore?", "work", "check_availability"},
		{"missing details", "Can you work out whether my two appointments run into each other? I haven't supplied either of their times or given you a calendar.", "clarify", ""},
		{"wording only", "Give me a line to put on a sticky note so I remember to take the recycling out.", "reply", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := workrun.ConversationRequest{Text: tc.text, CanStart: true, CanWork: true, LocalModel: true, PreferPlainReply: plain}
			attempts := 0
			ctx := agent.WithStructuredTrace(context.Background(), func(event agent.Event) {
				if event.Kind == agent.EventModelAttemptStarted {
					attempts++
				}
			}, time.Now, 1)
			started := time.Now()
			decision, err := workrun.RouteConversation(ctx, backend, request)
			t.Logf("provider=%s model=%s kind=%s tool=%q attempts=%d elapsed=%s answer=%q", provider, name, decision.Kind, decision.Tool, attempts, time.Since(started).Round(time.Millisecond), decision.Text)
			if err != nil {
				t.Fatal(err)
			}
			if tc.kind == "clarify" && plain && decision.Kind == "reply" && strings.Contains(decision.Text, "?") {
				return
			}
			if decision.Kind != tc.kind {
				t.Errorf("want %s, got %s", tc.kind, decision.Kind)
			}
			if !plain && tc.tool != "" && decision.Tool != tc.tool {
				t.Errorf("want tool %s, got %q", tc.tool, decision.Tool)
			}
		})
	}
}
