package workrun

import (
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/tools"
)

func changedFeatures(off string, tweaks map[string]extension.Tweak) extension.Features {
	return extension.NewFeatures(func(id string) bool { return id == off }, tweaks)
}

func TestARewrittenFeatureReachesTasksAndQuickReplies(t *testing.T) {
	features := changedFeatures("", map[string]extension.Tweak{
		"reply-style": {Texts: map[string]string{"style": "Talk like a pirate."}, Added: "Sign off with a wave."},
		"documents":   {Texts: map[string]string{"quality": "Check the sums twice."}}})
	for _, compact := range []bool{false, true} {
		prompt := systemPrompt(Request{ForegroundApp: true, Mode: action.Draft, Contract: artifact.InspectionContract(), Features: features}, compact)
		for _, want := range []string{"Talk like a pirate.", "Sign off with a wave.", "Check the sums twice.", "cannot widen access or skip an approval"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("compact=%t prompt lacks %q", compact, want)
			}
		}
		if strings.Contains(prompt, "text message to a friend") {
			t.Error("the words it replaced are still there")
		}
	}
	for _, system := range []string{compactSystem(features), routingSystem(features), plainConversationTurn(ConversationRequest{Text: "hi", Features: features}).System} {
		if !strings.Contains(system, "Talk like a pirate.") || !strings.Contains(system, "Sign off with a wave.") {
			t.Error("a quick reply misses the change")
		}
	}
}

func TestAFeatureThatIsOffTakesItsToolsAndWords(t *testing.T) {
	surface := []agent.Tool{tools.Calculate{}, todoTool{}}
	request := Request{ForegroundApp: true, Mode: action.Inspect, Contract: artifact.InspectionContract(), Features: changedFeatures("calculations", nil)}
	kept := withoutSwitchedOff(request, false, surface)
	if len(kept) != 1 || kept[0].Definition().Name != (todoTool{}).Definition().Name {
		t.Fatalf("kept %d", len(kept))
	}
	if strings.Contains(systemPrompt(request, false), "Use calculate for exact totals") {
		t.Fatal("still told to use a tool that is gone")
	}
	request.Features = changedFeatures("memory", nil)
	if prompt := systemPrompt(request, true); !strings.Contains(prompt, "Memory is switched off") || strings.Contains(prompt, "memory_remember for") {
		t.Fatal("memory is off but still described")
	}
	routed := ConversationRequest{LearnFromChats: true, Continuity: `{"current_memories":["tea"],"earlier":"x"}`, Features: request.Features}.withoutMemory()
	if routed.LearnFromChats || strings.Contains(routed.Continuity, "tea") || !strings.Contains(routed.Continuity, "earlier") {
		t.Fatalf("%+v", routed)
	}
	if coding := (Request{EnableCode: true, Features: changedFeatures("coding", nil)}); coding.codeEnabled() {
		t.Fatal("coding is off but still offered")
	}
}
