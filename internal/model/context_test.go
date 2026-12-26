package model

import "testing"

func TestModelContextLimitsUseExactIdentitiesAndDeploymentFallback(t *testing.T) {
	for _, item := range []struct {
		provider, model string
		window          int
	}{{"openai", "gpt-5.6", 1050000}, {"openai", "gpt-5-mini", 400000}, {"anthropic", "claude-sonnet-5", 1000000}, {"anthropic", "claude-haiku-4-5", 200000}, {"gemini", "gemini-3.5-flash", 1048576}, {"codex-cli", "gpt-6-luna", 272000}, {"codex-cli", "gpt-6.2-sol", 500000}, {"codex-cli", "a-model-released-tomorrow", 272000}, {"azure-openai", "gpt-5.6", 32768}, {"openai", "gpt-5.6-private-deployment", 32768}} {
		p := ContextPolicy(item.provider, item.model)
		if p.Window != item.window || p.InputLimit()+p.OutputReserve >= p.Window {
			t.Fatal(item, p)
		}
	}
	// Byte counting on an unknown encoding made the Codex route compact or
	// refuse a modest workspace at ~26 KB; it now counts tokens.
	if p, text := ContextPolicy("codex-cli", "gpt-6-luna"), "Submission deadline: Monday 21 December 2026, 23:59 SGT, via the Fund portal."; p.Count(text) >= len(text)/2 {
		t.Fatal("Codex route still counts bytes as tokens", p.Count(text))
	}
	for _, name := range CodexCLIModels() {
		if _, ok := codexCLIWindows[name]; !ok {
			t.Fatal("listed Codex model has no window", name)
		}
	}
	if p := ContextPolicy("openai", "gpt-6.2-sol"); p.InputLimit() > 922000 {
		t.Fatal("ignored input-only provider limit", p)
	}
}
