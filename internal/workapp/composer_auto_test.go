package workapp

import (
	"testing"

	appconfig "github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func TestAutoLevelsRecommendWithinTheChatProvider(t *testing.T) {
	models := []ComposerModel{{Provider: "anthropic", Model: "claude-sonnet-5"}, {Provider: "other", Model: "tiny-haiku"}, {Provider: "anthropic", Model: "claude-haiku-5-5"}, {Provider: "anthropic", Model: "claude-opus-5-6", Unavailable: "no key"}}
	chat := appconfig.Defaults{Provider: "anthropic", Model: "claude-sonnet-5"}
	levels := AutoLevels(appconfig.AutoModel{Models: map[string]appconfig.Defaults{"standard": {Provider: "other", Model: "tiny-haiku"}, "high": {Provider: "gone", Model: "gone"}}}, models, chat)
	if levels[0].Use.Model != "claude-haiku-5-5" || levels[1].Use.Provider != "other" || levels[1].Recommended != chat || levels[2].Use != chat {
		t.Fatalf("%+v", levels)
	}
	if hasFamily("gemini-2", "mini") || !hasFamily("gpt-5-mini", "mini") {
		t.Fatal("a family must be a whole word of the model name")
	}
}

func TestApplyAutoSetsModelAndBudget(t *testing.T) {
	options := RunOptions{ModelProvider: "a", ModelName: "b", MaxSteps: 24}
	if err := ApplyAuto(&options, workrun.ConversationDecision{Kind: "work"}); err != nil || options.ModelName != "b" {
		t.Fatal("without Auto nothing changes", err)
	}
	if err := ApplyAuto(&options, workrun.ConversationDecision{Kind: "work", Level: "high", AutoProvider: "a", AutoModel: "big"}); err != nil || options.ModelName != "big" || options.MaxSteps != 48 {
		t.Fatal(options, err)
	}
}
