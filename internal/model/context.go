package model

import "github.com/gongahkia/bag-of-noids/internal/agent"

// Published limits are exact model identities, never inferred from a family
// prefix or an Azure deployment name. See docs/MODEL_CONTEXT_BUDGETS.md.
func ContextPolicy(provider, name string) agent.ContextPolicy {
	p := agent.ContextPolicy{Provider: provider, Model: name, Window: 32768, OutputReserve: 4096, Source: "unknown deployment fallback"}
	if provider == "openai" {
		switch name {
		case "gpt-5.6", "gpt-5.6-sol", "gpt-5.6-terra", "gpt-5.6-luna":
			p.Window = 1050000
			p.Source = "OpenAI published model limit"
		case "gpt-6.2-sol":
			p.Window = 1050000
			p.MaxInput = 922000
			p.Source = "OpenAI published model limit"
		case "gpt-5-mini", "gpt-5-mini-2025-08-07":
			p.Window = 400000
			p.Source = "OpenAI published model limit"
		}
		if p.Source == "OpenAI published model limit" {
			p.Encoding = "o200k_base"
			p.OutputReserve = 32768
		}
	}
	// The Codex CLI route serves its own model catalogue. Use the default
	// window the signed-in CLI reports for these exact IDs, not the larger
	// opt-in maximum; Codex applies its own effective-window margin.
	if provider == "codex-cli" {
		p.Window, p.Encoding, p.OutputReserve, p.Source = codexCLIMinimum, "o200k_base", 32768, "smallest Codex CLI model limit"
		if window, ok := codexCLIWindows[name]; ok {
			p.Window, p.Source = window, "Codex CLI reported model limit"
		}
	}
	if provider == "anthropic" {
		switch name {
		case "claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5", "claude-fable-5-2", "claude-sonnet-5", "claude-sonnet-4-6", "claude-opus-4-6":
			p.Window = 1000000
			p.OutputReserve = 8192
			p.Source = "Anthropic published model limit"
		case "claude-opus-4-5", "claude-sonnet-4-5", "claude-haiku-4-5":
			p.Window = 200000
			p.OutputReserve = 8192
			p.Source = "Anthropic published model limit"
		}
	}
	if provider == "gemini" && name == "gemini-3.5-flash" {
		p.Window = 1048576
		p.MaxInput = 1048576
		p.OutputReserve = 8192
		p.Source = "Google published model limit"
	}
	return p.Normalized()
}

// codexCLIWindows are the default context windows the signed-in Codex CLI
// (0.174.0) reported for its listed models on 2026-12-09. The 872,000-token
// maximum is opt-in in Codex and not used.
var codexCLIWindows = map[string]int{
	"gpt-6.3-astra": 272000,
	"gpt-6.2-sol":   500000, "gpt-6.2-astra": 272000, "gpt-6.1-terra": 500000, "gpt-6.1-sol": 500000,
	"gpt-6-astra": 272000, "gpt-6-sol": 272000, "gpt-6-luna": 272000, "gpt-5.6-luna": 272000,
}

// codexCLIMinimum is the smallest window any Codex CLI model reported on
// 2026-12-27. The app can pick a model released after this list was written,
// and the general fallback is too small for an ordinary chat.
const codexCLIMinimum = 272000

// CodexCLIModels lists the Codex CLI models with a known context window, in
// the order the CLI lists them. The first is the CLI's default.
func CodexCLIModels() []string {
	return []string{"gpt-6.2-sol", "gpt-6.3-astra", "gpt-6.2-astra", "gpt-6.1-terra", "gpt-6.1-sol", "gpt-6-astra", "gpt-6-sol", "gpt-6-luna", "gpt-5.6-luna"}
}
