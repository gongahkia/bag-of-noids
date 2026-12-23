package workrun

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// alwaysAskSetting marks settings changes that remove, forget or reset
// something. They keep asking even when the user always allows other changes
// to the same setting.
var alwaysAskSetting = regexp.MustCompile(`(?i)remove|forget|delete|uninstall|clear|revoke|rollback|roll_back|reset|disable|cancel`)

// alwaysAskSettings run new code, reach accounts, move data or widen access,
// so every change is reviewed on its own. Memory saves are reviewed because
// the host could not confirm the text is a lasting fact; a standing rule
// would let injected text from a page or email become permanent memory.
var alwaysAskSettings = map[string]bool{"memory": true, "extension_setup": true, "mcp_setup": true, "connection_setup": true, "connections": true,
	"data_action": true, "retention": true, "memory_sync": true, "usage_limits": true, "folder": true, "output_action": true, "schedule": true,
	"followup": true, "routine": true, "feature": true, "noid": true}

// rememberScope decides what "Always allow" would cover for one approval.
// ok is false for approvals that must always ask: external sends and
// publishing ("action"), browser and desktop control, and destructive
// settings changes. Kinds with their own permission stores (file_access,
// schedule_change, mcp_call, extension_call) are handled by those stores.
func rememberScope(kind string, preview any) (scope, label string, ok bool) {
	switch kind {
	case "command":
		argv, _ := preview.([]string)
		if len(argv) == 0 {
			return "", "", false
		}
		text := strings.Join(argv, " ")
		if len(text) > 160 {
			text = text[:157] + "…"
		}
		return strings.Join(argv, "\x00"), "Run `" + text + "` without asking", true
	case "connected_read":
		raw, err := json.Marshal(preview)
		if err != nil {
			return "", "", false
		}
		var value struct{ Connector, Operation string }
		if json.Unmarshal(raw, &value) != nil || value.Connector == "" || value.Operation == "" {
			return "", "", false
		}
		return value.Connector + "\x00" + value.Operation, fmt.Sprintf("Read %s from %s without asking", strings.ReplaceAll(value.Operation, "_", " "), value.Connector), true
	case "web_access":
		review, isReview := preview.(WebAccessReview)
		if !isReview {
			return "", "", false
		}
		origins := strings.Join(review.Origins, ",")
		what := "web research"
		if origins != "" {
			sites := make([]string, 0, len(review.Origins))
			for _, origin := range review.Origins {
				// Show sites as people write them; the rule keeps the exact origins.
				site := strings.TrimPrefix(strings.TrimPrefix(origin, "https://"), "http://")
				sites = append(sites, strings.TrimPrefix(site, "www."))
			}
			what = "web research on " + strings.Join(sites, ", ")
		}
		return review.Scope + "\x00" + origins + "\x00" + review.SearchProvider, "Allow " + what + " without asking", true
	case "app_change":
		raw, err := json.Marshal(preview)
		if err != nil {
			return "", "", false
		}
		var value map[string]any
		if json.Unmarshal(raw, &value) != nil {
			return "", "", false
		}
		setting, _ := value["setting"].(string)
		action, _ := value["action"].(string)
		if setting == "" || alwaysAskSettings[setting] || alwaysAskSetting.MatchString(action) || alwaysAskSetting.MatchString(setting) {
			return "", "", false
		}
		describe := strings.ReplaceAll(setting, "_", " ")
		if action != "" {
			describe += " (" + strings.ReplaceAll(action, "_", " ") + ")"
		}
		return setting + "\x00" + action, "Allow " + describe + " changes without asking", true
	}
	return "", "", false
}
