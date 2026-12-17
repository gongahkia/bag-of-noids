package tools

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/knowledge"
)

// SkillOffer is shared by all calls in a single foreground run. Only the
// owner of its live interaction can accept the exact instructions.
type SkillOffer struct {
	Review      func(context.Context, any) (bool, error)
	UserMessage string
	// Recorded returns the tool calls the task being remembered actually made
	// (the chat's previous turns, from their activity records). When it has
	// steps, the skill is checked against them and they are appended.
	Recorded func() []RecordedStep
	// KnownTool reports whether a name is one of this run's tools.
	KnownTool func(string) bool
	asked     atomic.Bool
}

var privateSkillText = regexp.MustCompile(`(?i)\b(?:\d{1,5}-[\w-]{43}(?:[^\w-]|$)|(?:sk-|gh[pousr]_|github_pat_|eyJ)[\w.-]{10,}|(?:password|passcode|passphrase|authorization|api[-_ ]?key|(?:access|refresh|auth|id|session)[-_ ]?token|secret|token|cookie|otp)["']?\s*[:=]|bearer\s+\S+)|-----BEGIN [A-Z ]*PRIVATE KEY-----`)

func (o *SkillOffer) ask(ctx context.Context, store knowledge.Store, name, body string) (agent.ToolResult, error) {
	// A shortened procedure cannot override a refusal or hide credentials
	// elsewhere in the request. Explicit review covers softer concerns.
	deny, _ := memorySuitability(o.UserMessage, body)
	if o.Review == nil || negativeRemember.MatchString(o.UserMessage) || deny != "" || privateSkillText.MatchString(o.UserMessage) {
		return agent.ToolResult{}, errors.New("do not offer or save a skill for this request")
	}
	if o.Recorded != nil {
		known := o.KnownTool
		if known == nil {
			known = func(string) bool { return false }
		}
		grounded, err := checkRecordedSkill(body, o.Recorded(), known)
		if err != nil {
			return agent.ToolResult{}, err
		}
		body = grounded
	}
	if err := knowledge.ValidateTextSkill(name, body); err != nil {
		return agent.ToolResult{}, err
	}
	preview := name + "\n" + body
	if len(body) > 4000 || strings.HasPrefix(body, "/") || privateSkillText.MatchString(preview) ||
		memoryCredential.MatchString(preview) || privateBrowserDetail(preview) {
		return agent.ToolResult{}, errors.New("use short, self-contained instructions without secrets, commands or hidden characters")
	}
	all, err := store.ListSkills(false)
	if err != nil {
		return agent.ToolResult{}, err
	}
	for _, existing := range all {
		if strings.EqualFold(existing.Title, name) || strings.EqualFold(existing.ID, name) {
			return agent.ToolResult{}, errors.New("a skill with this name already exists. Use it if enabled or let the owner edit it in Memory")
		}
	}
	if !o.asked.CompareAndSwap(false, true) {
		return agent.ToolResult{}, errors.New("a skill was already offered in this task. Do not ask again")
	}
	approved, err := o.Review(ctx, map[string]string{"setting": "memory", "action": "save_skill", "name": name, "instructions": body})
	if err != nil {
		return agent.ToolResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	if !approved {
		content, err := success(map[string]string{"status": "declined", "effect": "Nothing saved. Do not ask again."})
		return agent.ToolResult{Content: content}, err
	}
	saved, err := store.ReviewTextSkill("create", "", "", name, body)
	if err != nil {
		return agent.ToolResult{}, err
	}
	content, err := success(map[string]string{"status": "saved", "id": saved.ID, "name": saved.Title, "effect": "Saved in Memory across chats. No actions, permissions or schedules were added."})
	return agent.ToolResult{Content: content}, err
}
