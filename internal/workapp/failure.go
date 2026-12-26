package workapp

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/uisnapshot"
)

var modelTurnPrefix = regexp.MustCompile(`^(model turn \d+: )+`)

// failureMessage says in the chat what went wrong and what to do about it. The
// original wording is one tap away, for a bug report.
func failureMessage(runError string, status ModelStatus) message {
	text := explainRunFailure(runError, status)
	result := &uisnapshot.Result{Kind: "notice", Title: "What went wrong", Tone: "error", Summary: text}
	if detail, _, _ := strings.Cut(strings.TrimSpace(runError), agent.SoFarMark); !strings.Contains(text, detail) {
		result.Lines = []string{detail}
	}
	return message{role: "Bag of Noids", text: text, result: result}
}

func explainRunFailure(runError string, status ModelStatus) string {
	detail, request, failed := strings.Cut(strings.TrimSpace(runError), "; provider_request=")
	detail = modelTurnPrefix.ReplaceAllString(detail, "")
	lower := strings.ToLower(detail)
	provider := strings.TrimSpace(status.Provider)
	selected := strings.TrimSpace(status.Model)
	if selected == "" {
		selected = "your chat model"
	}
	var asked agent.ProviderDiagnostic
	if failed {
		_ = json.NewDecoder(strings.NewReader(request)).Decode(&asked)
	}
	if _, limit, stopped := strings.Cut(detail, "agent stopped after reaching the "); stopped && strings.Contains(limit, "-step limit") {
		var soFar string
		if _, quoted, found := strings.Cut(limit, agent.SoFarMark); found {
			_ = json.NewDecoder(strings.NewReader(quoted)).Decode(&soFar)
		}
		if soFar != "" {
			return "I ran out of steps before this was finished.\n\n" + soFar
		}
		return "This took more steps than I can do in one go. Ask me to carry on."
	}
	if stuck, quoted, found := strings.Cut(detail, agent.SoFarMark); found && strings.HasPrefix(stuck, agent.StuckMessage) {
		var soFar string
		if _ = json.NewDecoder(strings.NewReader(quoted)).Decode(&soFar); soFar != "" {
			return "I couldn’t finish all of this.\n\n" + soFar
		}
	}
	switch {
	case config.IsRetiredLocalProvider(provider) || strings.Contains(lower, "custom provider "+config.RetiredLocalProviderID):
		return config.RetiredLocalModelNotice
	case strings.Contains(lower, "connection refused"):
		return "I couldn’t reach " + selected + ". Check that it’s running, or choose another model in Settings → Models."
	case strings.Contains(lower, "unknown provider") || strings.Contains(lower, "no direct bag of noids"):
		return "The model you chose is no longer available. Choose another in Settings → Models, then send that again."
	case asked.Status == 401 || asked.Status == 403 || strings.Contains(lower, "unauthorized") || strings.Contains(lower, "forbidden") || strings.Contains(lower, "status 401") || strings.Contains(lower, "status 403"):
		return "I couldn’t sign in to " + selected + ". Check its key or sign in again in Settings → Models, then send that again."
	case asked.QuotaExhausted():
		return "Your plan for " + selected + " has run out. Top it up, or choose another model in Settings → Models."
	case asked.Status == 429:
		return selected + " is turning requests away for now. Try again in a minute."
	case strings.Contains(lower, "larger context window") || strings.Contains(lower, "input budget") || strings.Contains(lower, "model context"):
		return "That’s more than the model can read at once. Ask for a smaller part of it, or choose another model in Settings → Models."
	case strings.Contains(detail, "Noids stopped this turn because Codex"):
		return "I stopped because the model tried to use a tool of its own that I don’t allow. Try sending that again."
	case asked.Code == "cli_timeout":
		return selected + " took too long to answer. Try sending that again."
	case strings.Contains(detail, agent.ErrBudget.Error()):
		return "I reached the limit for one task before I could finish. Ask me to carry on."
	case failed:
		return selected + " stopped before I could finish. Try sending that again. If it keeps happening, choose another model in Settings → Models."
	}
	return "I couldn’t finish that. " + detail
}
