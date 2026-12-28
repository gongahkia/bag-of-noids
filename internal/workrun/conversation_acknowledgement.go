package workrun

import "strings"

// QuickAcknowledgement recognizes whole messages, never actionable fragments.
// Missing confidence costs an ordinary route, not a suppressed useful answer.
func QuickAcknowledgement(request ConversationRequest) (ConversationDecision, bool) {
	if request.ReplyToTaskID != "" || len(request.Text) > 160 || validateConversationRequest(request) != nil || !request.canReact() {
		return ConversationDecision{}, false
	}
	text := strings.ToLower(strings.TrimSpace(request.Text))
	if strings.ContainsAny(text, "?\n\r\t") {
		return ConversationDecision{}, false
	}
	text = strings.TrimRight(text, "!.")
	var kind string
	switch text {
	case "👍", "❤️", "😂", "😮", "😢", "🎉":
		return ConversationDecision{Kind: "reply", Text: "Acknowledged.", Reaction: "silent"}, true
	case "thanks", "thank you", "thanks bag of noids", "thank you bag of noids", "appreciate it", "thanks, that was helpful", "thanks bag of noids, that was helpful", "thank you, that was helpful":
		kind = "appreciation"
	case "haha", "hahaha", "hahahaha", "lol", "haha that's hilarious", "haha, that's hilarious":
		kind = "laughter"
	case "nice, that's great", "that's great", "that was helpful", "great answer":
		kind = "praise"
	case "see you", "goodbye", "bye", "bye bag of noids":
		kind = "farewell"
	case "hi", "hello", "hello bag of noids", "hey bag of noids":
		kind = "greeting"
	default:
		return ConversationDecision{}, false
	}
	_, _, fallback := AcknowledgementPresentation(kind)
	return ConversationDecision{Kind: "reply", Text: fallback, Reaction: kind}, true
}

func (request ConversationRequest) canReact() bool {
	return !request.AcknowledgementBlocked && !request.HasFiles && !request.PlanFirst && AcknowledgementContextSafe(request.Tasks, request.Recent)
}

// Review and uncertain-task context always stays on the ordinary router. An
// outstanding question may be asking for a consequential confirmation.
func AcknowledgementContextSafe(tasks []ConversationTask, recent []ConversationMessage) bool {
	for _, task := range tasks {
		if task.NeedsInspection || task.CanCorrectAction || task.CanApprove || task.CanRevisePlan || task.CanReviewInputs || (task.State != "running" && task.State != "completed") {
			return false
		}
	}
	for i := len(recent) - 1; i >= 0; i-- {
		if recent[i].Role != "assistant" {
			continue
		}
		text := strings.ToLower(recent[i].Text)
		for _, marker := range []string{"?", "approve", "confirm", "authoriz", "send it", "go ahead", "shall i", "should i", "would you like"} {
			if strings.Contains(text, marker) {
				return false
			}
		}
		break
	}
	return true
}

// The vocabulary is presentation metadata, not a new dispatch kind. Existing
// readers retain the ordinary, nonempty reply text for every acknowledgement.
func AcknowledgementPresentation(kind string) (emoji, level, fallback string) {
	switch kind {
	case "silent":
		return "", "subtle", "Acknowledged."
	case "👍", "❤️", "😂", "😮", "😢", "🎉":
		return kind, "subtle", kind
	case "appreciation":
		return "❤️", "subtle", "You're welcome."
	case "laughter":
		return "😂", "subtle", "Haha!"
	case "praise":
		return "🙌", "subtle", "Thanks for the kind words."
	case "farewell":
		return "👋", "subtle", "Take care!"
	case "greeting":
		return "👋", "expressive", "Hello!"
	default:
		return "", "", ""
	}
}
