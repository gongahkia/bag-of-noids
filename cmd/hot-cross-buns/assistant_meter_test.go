package main

import (
	"os"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	sharedusage "github.com/gongahkia/hot-cross-buns/internal/usage"
)

func requireMatchedAssistantModel(t *testing.T) {
	t.Helper()
	if codexOrchestratorModel() != "gpt-6-luna" || os.Getenv("HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_EFFORT") != "medium" ||
		os.Getenv("HOT_CROSS_BUNS_PIN_WORK_MODEL") != "1" || os.Getenv("HOT_CROSS_BUNS_BASIC_RECALL") != "1" ||
		os.Getenv("OPENAI_API_KEY") != "" || os.Getenv("ANTHROPIC_API_KEY") != "" {
		t.Fatal("use the pinned Codex model at medium effort, basic recall and no API keys")
	}
}

func (m replayMeter) matches(provider string, reports ...agent.Usage) bool {
	requests, tokens := 0, int64(0)
	for _, u := range reports {
		if u.UnknownRequests != 0 || u.Estimated || (u.ModelRequests != 0 && !u.Reported) {
			return false
		}
		requests += u.ModelRequests
		tokens += u.InputTokens + u.OutputTokens
	}
	return requests > 0 && tokens > 0 && m.Providers[provider] == requests && m.Requests == requests &&
		m.ReportedTokens == tokens && m.EstimatedRequests == 0 && m.FailedRequests == 0 && m.Unfinished == 0
}

func TestAssistantMeterChecksActualModelAndChargeState(t *testing.T) {
	report := agent.Usage{ModelRequests: 1, Reported: true, InputTokens: 123, OutputTokens: 12}
	charge := sharedusage.Charge{Provider: "codex-cli/selected", Tokens: 135, FinishedAt: time.Now()}
	charges := map[string]sharedusage.Charge{"1": charge, "2": charge}
	verified := func() bool {
		return replayMeterDelta(nil, charges).matches(charge.Provider, report, report)
	}
	if !verified() {
		t.Fatal("rejected two metered calls")
	}
	for _, modify := range []func(*sharedusage.Charge){
		func(c *sharedusage.Charge) { c.Provider = "codex-cli/other" },
		func(c *sharedusage.Charge) { c.Failed = true },
		func(c *sharedusage.Charge) { c.Estimated = true },
		func(c *sharedusage.Charge) { c.FinishedAt = time.Time{} },
		func(c *sharedusage.Charge) { c.Tokens-- },
	} {
		bad := charge
		modify(&bad)
		charges["2"] = bad
		if verified() {
			t.Fatal("accepted a mismatched charge")
		}
	}
	delete(charges, "2")
	if verified() {
		t.Fatal("accepted a missing charge")
	}
}
