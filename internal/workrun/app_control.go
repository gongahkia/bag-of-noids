package workrun

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/scheduleaccess"
)

// AppController is the foreground application's narrow settings boundary.
// Implementations expose display-safe projections, never arbitrary commands,
// files, credentials, or configuration documents.
type AppController interface {
	Inspect(context.Context, AppQuery) (any, error)
	Prepare(context.Context, AppChange) (AppMutation, error)
}

// AppNotes is optional: a line about this profile the model needs to choose
// the right topic, such as which people are in the basket.
type AppNotes interface{ Notes() string }

type AppQuery struct {
	Examples       []map[string]string `json:"examples,omitempty"`
	Query          string              `json:"query,omitempty"`
	Page           int                 `json:"page,omitempty"`
	ConversationID string              `json:"-"`
	Topic          string              `json:"topic"`
	ID             string              `json:"id,omitempty"`
}

type AppChange struct {
	ConversationID string          `json:"-"`
	Reminder       bool            `json:"-"`
	Summary        string          `json:"-"`
	Setting        string          `json:"setting"`
	Value          json.RawMessage `json:"value"`
}

func queuedChangeName(change AppChange, mutation AppMutation) string {
	name := mutation.Summary
	if name == "" {
		name = change.Setting
	}
	if runes := []rune(name); len(runes) > 200 {
		name = string(runes[:200])
	}
	return name
}

type AppMutation struct {
	ScheduleReview *scheduleaccess.Review
	ApplySchedule  func(context.Context, string) (any, error)
	Summary        string
	Preview        any
	Review         bool
	AfterReply     bool
	AfterRun       bool
	// Apply revalidates any settings or targets captured by Prepare.
	Apply func(context.Context) (any, error)
	// Discard releases anything Prepare staged, such as reviewed extension
	// code, when the change is declined or cannot be applied.
	Discard func()
}

// AppAgreement is a host-constructed review, never model-authored approval UI.
type AppAgreement struct {
	Title  string   `json:"title"`
	Action string   `json:"action"`
	Lines  []string `json:"agreement"`
}

const appInspectionTool = "bag_of_noids_app_inspect"

type appTool struct {
	controller AppController
	request    Request
	write      bool
	extensions *extensionDecisions
}

// Inspection and setup share one turn. Serialize proposals so concurrent
// calls cannot queue more install cards behind a decline.
type extensionDecisions struct {
	sync.Mutex
	discovered bool
	declined   bool
}

func applicationTools(controller AppController, request Request) []agent.Tool {
	if controller == nil || !request.ForegroundApp {
		return nil
	}
	decisions := &extensionDecisions{}
	return []agent.Tool{appTool{controller: controller, request: request, extensions: decisions}, appTool{controller: controller, request: request, write: true, extensions: decisions}}
}

func (t appTool) Definition() agent.ToolDefinition {
	if !t.write {
		notes := ""
		if controller, ok := t.controller.(AppNotes); ok {
			notes = controller.Notes()
		}
		return agent.ToolDefinition{Name: appInspectionTool, Description: "Discover installed extensions by topic extensions and optional query before creating a tool. Inspect an exact extension id for source and schemas. Read Bag of Noids' file search root, working and recent folders (topic folders), actual settings, available models, usage, data/retention, recovery, connections, outputs, terminal appearance/navigation, shortcuts, voice preferences, memory sync, schedules, attention (pending reviews, due checks and blockers), routines (optional id and up to 3 example parameter maps), meetings (prepare briefs and draft follow-ups), this chat's followups, what friends' bags asked or answered (topic basket: people the user knows whose assistants can be asked when they are free, their plans, their setup or a question), the user's own other laptops and the tasks given to them (topic laptops: they can read folders that are only there), or the person's own noid (topic look: the character above the chat and its name), or the noids the person made (topic noids: named helpers such as a research or audit noid, each with a purpose and instructions). For \"how have you been doing this week?\" use topic scorecard and answer honestly with its numbers, counting corrections, failed checks and ignored items as misses. To connect a new service from the chat, first inspect topic connector_sources with query set to the service: it lists saved connections, the subscription's own apps and remote servers in the official MCP registry; use one that fits before building. To build, use update setting connector with action add (a remote MCP server URL, auth none, bearer or oauth, and the read or search tool), which the person reviews; a key is entered in Connections, never in the chat, and kept in the Keychain; then action prove with operation read or search and real arguments, and say it works only if verified is true. For \"is my Gmail or calendar working?\" or setup questions use topic setup: it makes one real read-only call per Google service through the signed-in subscription and says how to fix a failure. For \"what are you looking after for me?\" use topic looking_after: every schedule, this chat's watches and follow-up checks and what waits on the person, in one read; answer with each item and how to pause or stop it. Schedules supports optional id, query (title/id filter), and page (50 tasks per page); inspect the exact id to read its full prompt and expected_digest. Use before answering current-state questions or preparing changes. For feedback such as 'too noisy', inspect followups and identify the affected check; ask which check or what should change when unclear. Offer a scoped notification-condition, frequency or pause change through bag_of_noids_app_update for review. A saved feedback rating alone does not alter checks. Report the actual mutation outcome. No secrets are returned. Optional id selects a retained output run or an exact follow-up." + notes, Parameters: json.RawMessage(`{"type":"object","properties":{"topic":{"type":"string","enum":["extensions","settings","models","usage","data","recovery","connections","mcp","folders","outputs","terminal","shortcuts","voice","followups","looking_after","steering","setup","connector_sources","scorecard","schedules","attention","routines","meetings","memory_sync","memory_synthesis","look","noids","basket","laptops"]},"id":{"type":"string","maxLength":128},"query":{"type":"string","maxLength":256},"page":{"type":"integer","minimum":1,"maximum":1000},"examples":{"type":"array","maxItems":3,"items":{"type":"object","additionalProperties":{"type":"string"}}}},"required":["topic"],"additionalProperties":false}`)}
	}
	return agent.ToolDefinition{Name: "bag_of_noids_app_update", Description: "Change a Bag of Noids-owned setting only when the user asks. First inspect its topic: inspection returns current state and the exact update_help reference. Use only existing provider/model and action identities. connection_setup can create reviewed public connection configuration; mcp_setup connect can configure, trust and verify a specified project’s MCP server with one exact review in this chat; no workspace switch is needed. extension_setup creates (from instructions and small script tools you write), updates (reviewed as a diff), rolls back, enables, disables or removes the user's Bag of Noids extensions after one exact code review; inspect extensions first. Inspect connections or mcp first; never pass tokens, secrets or secret-bearing command arguments. Changes affect future requests; running work, permissions and external-action approval remain host-controlled. Use snooze_update for an exact retained attention item and routine for an exact reviewed saved routine edit. Schedule and followup support conversational create/edit/pause/resume (schedules also cancel), explicit date windows, reviewed read/draft scope and routines. Inspect before edits; preserve expected_digest. Schedule date bounds must be structured, never only prompt text. Explain schedules in words. Never supply permission decisions in arguments, expose credentials/keys, or claim pending/declined updates succeeded. Respect a decline; do not propose the same action again without fresh user instructions. Higher-impact changes pause for exact review. For credential setup, local downloads and CLI login use their dedicated Models/Connections controls. Do not grant unrequested capabilities. When the person asks to change how you or their noid look (the character above the chat; they may call it my noid, my guy, yourself or anything else), or to be or become something, use setting look, at once and with no review: the character turns into what it is called or described as. Always one line, in the shape of the thing; that style is a fixed part of the app. When the person asks for a new noid, helper or assistant of a kind (\"make me a research noid\"), or to change or remove one, inspect topic noids and use setting noid. When the person wants one of your own features to work differently, or off (how you reply, draw, remember, research, use helpers), inspect topic extensions and use setting feature, or extension_setup enable or disable", Parameters: json.RawMessage(`{"type":"object","properties":{"setting":{"type":"string","enum":["extension_setup","work_effort","model","specialist_model","theme","terminal","retrieval","usage_limits","usage_pause","retention","connections","connection_setup","mcp_setup","folder","shortcuts","chat_learning","chat_history","voice","recovery","data_action","output_action","followup","schedule","snooze_update","routine","memory_sync","memory_synthesis","steering","connector","look","noid","feature","basket","laptop"]},"value":{"type":"object"}},"required":["setting","value"],"additionalProperties":false}`)}
}

// DecodeAppArguments also protects adapters from unknown keys and trailing
// values. Tool arguments are data and are never interpreted by a shell.
func DecodeAppArguments(data json.RawMessage, target any) error {
	if len(data) == 0 || len(data) > 16*1024 || bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return errors.New("app request must be a JSON object of at most 16 KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("unexpected trailing app request data")
	}
	return nil
}

func (t appTool) Execute(ctx context.Context, args json.RawMessage) (agent.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	var result any
	var err error
	if !t.write {
		var query AppQuery
		if err = DecodeAppArguments(args, &query); err != nil {
			return agent.ToolResult{}, err
		}
		query.ConversationID = t.request.ConversationID
		if t.request.OriginConversationID != "" {
			query.ConversationID = t.request.OriginConversationID
		}
		result, err = t.controller.Inspect(ctx, query)
		if value, ok := result.(map[string]any); ok && err == nil {
			copy := make(map[string]any, len(value)+1)
			for key, item := range value {
				copy[key] = item
			}
			copy["update_help"] = appUpdateHelp(query.Topic)
			result = copy
		} else if err == nil {
			result = map[string]any{"state": result, "update_help": appUpdateHelp(query.Topic)}
		}
		if err == nil && query.Topic == "extensions" && t.extensions != nil {
			response, encodeErr := appResult(result)
			if encodeErr == nil {
				t.extensions.Lock()
				t.extensions.discovered = true
				t.extensions.Unlock()
			}
			return response, encodeErr
		}
	} else {
		var change AppChange
		if err = DecodeAppArguments(args, &change); err != nil {
			return agent.ToolResult{}, err
		}
		change.ConversationID = t.request.ConversationID
		if t.request.OriginConversationID != "" {
			change.ConversationID = t.request.OriginConversationID
		}
		if change.Setting == "extension_setup" && t.extensions != nil {
			t.extensions.Lock()
			defer t.extensions.Unlock()
			if t.extensions.declined {
				return appResult(map[string]any{"status": "declined", "setting": change.Setting, "note": "The user declined extension setup. Wait for a new request."})
			}
			if !t.extensions.discovered {
				return agent.ToolResult{}, errors.New("inspect topic extensions first. Reuse a suitable installed tool or ask about enabling it before proposing new code")
			}
		}
		prepared, prepareErr := t.controller.Prepare(ctx, change)
		if prepareErr != nil {
			return agent.ToolResult{}, prepareErr
		}
		applied := false
		if prepared.Discard != nil {
			defer func() {
				if !applied {
					prepared.Discard()
				}
			}()
		}
		if prepared.Apply == nil && prepared.ApplySchedule == nil {
			return agent.ToolResult{}, errors.New("app change has no validated operation")
		}
		change.Summary = prepared.Summary
		if prepared.ScheduleReview != nil {
			result, applied, err := applySchedulingMutation(ctx, t.request, change, prepared)
			if err != nil {
				return agent.ToolResult{}, err
			}
			if !applied {
				return appResult(map[string]any{"status": "declined", "setting": change.Setting})
			}
			return appResult(map[string]any{"status": "applied", "setting": change.Setting, "result": result})
		}
		if prepared.Review {
			if t.request.ApproveAppChange == nil {
				return agent.ToolResult{}, errors.New("this change requires review in the foreground Bag of Noids app")
			}
			approved, approvalErr := t.request.ApproveAppChange(ctx, prepared.Preview)
			if approvalErr != nil {
				return agent.ToolResult{}, approvalErr
			}
			if !approved {
				if change.Setting == "extension_setup" && t.extensions != nil {
					t.extensions.declined = true
				}
				return appResult(map[string]any{"status": "declined", "setting": change.Setting})
			}
		}
		if err = ctx.Err(); err != nil {
			return agent.ToolResult{}, err
		}
		if prepared.AfterReply {
			if t.request.queueAppChange == nil {
				return agent.ToolResult{}, errors.New("this change requires a foreground reply lifecycle")
			}
			t.request.queueAppChange(change, prepared)
			applied = true // the host applies it after the reply
			return appResult(map[string]any{"status": "scheduled_after_reply", "setting": change.Setting, "preview": prepared.Preview, "note": "The host will apply this only after this response completes successfully. Do not claim it is already saved."})
		}
		if prepared.AfterRun {
			if t.request.AfterAppRun == nil {
				return agent.ToolResult{}, errors.New("this change needs the foreground app to finish its run first")
			}
			t.request.AfterAppRun(change, prepared)
			applied = true // the host applies it after the run
			return appResult(map[string]any{"status": "scheduled_after_reply", "setting": change.Setting, "preview": prepared.Preview, "note": "The host will apply this after the current run releases its profile lease. Do not claim it is already saved."})
		}
		result, err = prepared.Apply(ctx)
		applied = true
		if err == nil {
			if t.request.OnAppChange != nil {
				t.request.OnAppChange(change)
			}
			result = map[string]any{"status": "applied", "setting": change.Setting, "result": result}
		}
	}
	if err != nil {
		return agent.ToolResult{}, err
	}
	return appResult(result)
}

func applySchedulingMutation(ctx context.Context, request Request, change AppChange, prepared AppMutation) (any, bool, error) {
	if prepared.ScheduleReview == nil || prepared.ApplySchedule == nil || prepared.AfterReply || prepared.AfterRun {
		return nil, false, errors.New("invalid scheduling mutation")
	}
	choice := ""
	if prepared.Review || change.Reminder {
		if request.ApproveScheduleChange == nil {
			return nil, false, errors.New("this schedule change requires review in the foreground app")
		}
		var err error
		choice, err = request.ApproveScheduleChange(ctx, *prepared.ScheduleReview)
		if err != nil || choice == "deny" {
			return nil, false, err
		}
		if !scheduleaccess.ValidChoice(choice) {
			return nil, false, errors.New("invalid scheduling permission choice")
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	result, err := prepared.ApplySchedule(ctx, choice)
	if err == nil && request.OnAppChange != nil {
		request.OnAppChange(change)
	}
	return result, err == nil, err
}

func appResult(value any) (agent.ToolResult, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if len(data) > 128*1024 {
		return agent.ToolResult{}, errors.New("app result is too large; request a specific item")
	}
	return agent.ToolResult{Content: string(data)}, nil
}
