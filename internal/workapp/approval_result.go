package workapp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/basket"
	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
	"github.com/gongahkia/bag-of-noids/internal/mcpaccess"
	"github.com/gongahkia/bag-of-noids/internal/scheduleaccess"
	"github.com/gongahkia/bag-of-noids/internal/uisnapshot"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func approvalMessage(interaction workrun.Interaction) message {
	preview, err := json.Marshal(interaction.Preview)
	if err != nil {
		preview = json.RawMessage(`{"error":"Preview could not be encoded"}`)
	}
	result := message{
		approvalID: interaction.ID,
		role:       "Approval",
		text:       fmt.Sprintf("%s #%d\n%s\nUse /approve or /deny.", interaction.Kind, interaction.ID, preview),
		result: &uisnapshot.Result{
			Kind: "approval", Title: "Review requested action", Tone: "warning",
			Fields:  []uisnapshot.Field{{Label: "Request", Value: fmt.Sprint(interaction.ID)}, {Label: "Action", Value: interaction.Kind}},
			Preview: preview, Footer: "/approve to allow · /deny to refuse",
		},
	}

	var remember struct {
		Setting, Action, Reason string
		Text                    string `json:"saved_text"`
		Topic                   string `json:"retained_topic"`
	}
	if json.Unmarshal(preview, &remember) == nil && remember.Setting == "memory" {
		quoted := "“" + remember.Text + "”"
		switch remember.Action {
		case "remember":
			result.result.Title, result.result.Summary = "Remember this?", strings.TrimSpace(quoted+" "+remember.Reason)
		case "restore":
			result.result.Title, result.result.Summary = "Remember this again?", quoted+" You asked me to forget this before."
		case "reconcile":
			result.result.Title, result.result.Summary = "Replace what I remembered?", quoted+" This takes the place of more than one saved memory."
		case "forget":
			result.result.Title, result.result.Summary = "Forget this?", quoted+" Your earlier messages stay."
		case "withdrawal_topic":
			result.result.Title = "Leave this out of old chats too?"
			result.result.Summary = "I’m forgetting it either way. To skip it when I look back at old chats, I’d keep only this note: “" + remember.Topic + "”."
		}
	}
	var mcpRead struct {
		Kind       string              `json:"kind"`
		Connection workrun.MCPIdentity `json:"connection"`
		Tool       string              `json:"tool"`
		Arguments  json.RawMessage     `json:"arguments"`
	}
	if interaction.Kind == "app_change" && json.Unmarshal(preview, &mcpRead) == nil && mcpRead.Kind == "mcp_read" {
		result.result.Title = "Read from " + mcpRead.Connection.Server + "?"
		result.result.Summary = "Allow this MCP tool call once."
		result.result.Fields = []uisnapshot.Field{{Label: "Server", Value: mcpRead.Connection.Server}, {Label: "Tool", Value: mcpRead.Tool}, {Label: "Project", Value: mcpRead.Connection.Repository}, {Label: "Arguments", Value: string(mcpRead.Arguments)}}
		result.result.Preview = nil
		result.result.Footer = "The server declares this tool read-only. Review its purpose and arguments; this grants no later calls."
	}
	if review, ok := interaction.Preview.(mcpaccess.Review); ok && interaction.Kind == "mcp_call" {
		result.result.Title = "Use " + review.Connection.Server + "?"
		result.result.Summary = "Allow this call once, or always allow all tools and actions from this trusted MCP server."
		result.result.Preview = nil
		result.result.Fields = []uisnapshot.Field{{Label: "Server", Value: review.Connection.Server}, {Label: "Tool", Value: review.Tool}, {Label: "Project", Value: review.Connection.Repository}, {Label: "Arguments", Value: string(review.Arguments)}}
		result.result.Footer = "Always allow includes reads and actions from this exact server in this project until revoked in Settings → Permissions. Changed configuration or executable needs fresh approval. Task mode, access boundaries and action receipts still apply."
	}
	var extensionSetup struct {
		Setting, Action, ID, Name, Description, Effect string
		Hash                                           string `json:"bundle_sha256"`
		FromHash                                       string `json:"from_bundle_sha256"`
		Replaces                                       bool   `json:"replaces_installed"`
		Tools                                          []string
		Files                                          []struct{ Path, Content, Change, Diff string }
		Checks                                         []struct {
			Tool      string
			Arguments json.RawMessage
			Expect    string
			Exact     *string `json:"expect_exact"`
		}
		Network    []string
		Storage    bool
		FromAccess string `json:"from_access"`
	}
	if interaction.Kind == "app_change" && json.Unmarshal(preview, &extensionSetup) == nil && extensionSetup.Setting == "extension_setup" {
		titles := map[string]string{"trial": "Try extension", "create": "Install extension", "update": "Update extension", "rollback": "Roll back extension", "enable": "Enable extension", "disable": "Disable extension", "remove": "Remove extension"}
		result.result.Title = titles[extensionSetup.Action] + ": " + extensionSetup.ID
		result.result.Summary = extensionSetup.Description
		result.result.Preview = nil
		result.result.Fields = []uisnapshot.Field{{Label: "Extension", Value: extensionSetup.ID}}
		if extensionSetup.Name != "" {
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: "Name", Value: extensionSetup.Name})
		}
		if len(extensionSetup.Tools) > 0 {
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: "Tools", Value: strings.Join(extensionSetup.Tools, ", ")})
		}
		if len(extensionSetup.Tools) > 0 {
			network, storage := "None", "None"
			if len(extensionSetup.Network) > 0 {
				network = strings.Join(extensionSetup.Network, ", ")
			}
			if extensionSetup.Storage {
				storage = "A private data folder kept between calls"
				if extensionSetup.Action == "trial" {
					storage = "Temporary storage discarded after this trial"
				}
			}
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: "Network", Value: network}, uisnapshot.Field{Label: "Storage", Value: storage})
		}
		if extensionSetup.FromAccess != "" {
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: "Access before", Value: extensionSetup.FromAccess})
		}
		if extensionSetup.Hash != "" {
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: "Bundle SHA-256", Value: extensionSetup.Hash})
		}
		if extensionSetup.FromHash != "" && extensionSetup.Action == "trial" {
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: "Compare to", Value: extensionSetup.FromHash})
		} else if extensionSetup.FromHash != "" {
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: "Replaces version", Value: extensionSetup.FromHash})
		} else if extensionSetup.Replaces {
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: "Replaces", Value: "the installed extension with this id"})
		}
		var unchanged []string
		for _, file := range extensionSetup.Files {
			switch file.Change {
			case "unchanged":
				unchanged = append(unchanged, file.Path)
			case "changed", "removed":
				result.result.Sections = append(result.result.Sections, uisnapshot.ResultSection{Title: file.Path + " (" + file.Change + ")", Markdown: codeFence("changes.diff", file.Diff)})
			case "added":
				result.result.Sections = append(result.result.Sections, uisnapshot.ResultSection{Title: file.Path + " (added)", Markdown: codeFence(file.Path, file.Content)})
			default:
				result.result.Sections = append(result.result.Sections, uisnapshot.ResultSection{Title: file.Path, Markdown: codeFence(file.Path, file.Content)})
			}
		}
		if len(unchanged) > 0 {
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: "Unchanged", Value: strings.Join(unchanged, ", ")})
		}
		if len(extensionSetup.Checks) > 0 {
			var lines []string
			for _, check := range extensionSetup.Checks {
				line := check.Tool + " " + string(check.Arguments)
				if check.Expect != "" {
					line += " → expects “" + check.Expect + "”"
				} else if check.Exact != nil {
					line += " → exactly “" + *check.Exact + "”"
				}
				lines = append(lines, line)
			}
			title := "Example calls run before install"
			if extensionSetup.Action == "trial" {
				title = "Temporary example calls"
			}
			result.result.Sections = append(result.result.Sections, uisnapshot.ResultSection{Title: title, Lines: lines})
		}
		result.result.Lines = []string{extensionSetup.Effect}
		switch extensionSetup.Action {
		case "trial":
			result.result.Footer = "Allow once runs these checks only. The installed tools and saved permissions stay unchanged."
		case "create", "update":
			result.result.Footer = "Approve installs exactly these bytes. Disable, roll back or remove it later by asking in chat."
		default:
			result.result.Footer = "This decision applies only to the version shown."
		}
	}
	var extensionCall workrun.ExtensionReview
	if (interaction.Kind == "extension_call" || interaction.Kind == "app_change") && json.Unmarshal(preview, &extensionCall) == nil && extensionCall.Kind == "extension_call" {
		result.result.Title = "Run extension tool: " + extensionCall.Extension
		result.result.Summary = extensionCall.Effect
		result.result.Preview = nil
		result.result.Fields = []uisnapshot.Field{{Label: "Tool", Value: extensionCall.Tool}, {Label: "Arguments", Value: string(extensionCall.Arguments)}}
		if extensionCall.Steps > 0 {
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: "Step", Value: fmt.Sprintf("%d of %d", extensionCall.Step, extensionCall.Steps)})
		}
		if extensionCall.Hash != "" {
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: "Version", Value: extensionCall.Hash})
		}
		result.result.Footer = "Allow once runs this call. Always allow runs this tool without asking, in chat and in scheduled runs, until the extension's files change or you disable or remove it."
	}
	var skill struct{ Setting, Action, Name, Instructions string }
	if interaction.Kind == "app_change" && json.Unmarshal(preview, &skill) == nil && skill.Setting == "memory" && skill.Action == "save_skill" {
		result.result.Title = "Would you like me to save “" + skill.Name + "” as a skill?"
		result.result.Summary = skill.Instructions
		result.result.Fields = nil
		result.text = result.result.Title + "\n" + skill.Instructions + "\n/approve to save · /deny to skip"
		return result
	}
	var consolidation struct {
		Setting, Action, Effect string
		Title                   string `json:"proposed_title"`
		Summary                 string `json:"proposed_summary"`
		Sources                 []string
	}
	if interaction.Kind == "app_change" && json.Unmarshal(preview, &consolidation) == nil && consolidation.Setting == "memory" && consolidation.Action == "consolidate" {
		result.result.Title = "Combine these memories?"
		result.result.Summary = consolidation.Title
		result.result.Preview = nil
		result.result.Sections = []uisnapshot.ResultSection{{Title: "Proposed summary", Lines: strings.Split(consolidation.Summary, "\n")}, {Title: "Original source statements", Lines: consolidation.Sources}}
		result.result.Lines = []string{consolidation.Effect}
	}
	var routine struct {
		Setting, Name, Title, Description, Procedure, Effect string
		Parameters                                           map[string]string
		Sources, Effects                                     []string
		Requests                                             int   `json:"max_additional_model_requests"`
		Tokens                                               int64 `json:"max_additional_reported_tokens"`
	}
	if interaction.Kind == "app_change" && json.Unmarshal(preview, &routine) == nil && routine.Setting == "routine" {
		if routine.Title == "" {
			routine.Title = routine.Name
		}
		result.result.Title = "Use “" + routine.Title + "”?"
		result.result.Summary = routine.Description
		result.result.Preview = nil
		result.result.Fields = []uisnapshot.Field{{Label: "Skill", Value: routine.Name}, {Label: "Source prerequisites", Value: strings.Join(routine.Sources, ", ")}, {Label: "Allowed future effects", Value: strings.Join(routine.Effects, ", ")}, {Label: "Additional limits", Value: fmt.Sprintf("%d model requests · %d reported tokens; existing lower task limits apply", routine.Requests, routine.Tokens)}}
		names := []string{}
		for name := range routine.Parameters {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: name, Value: routine.Parameters[name]})
		}
		result.result.Sections = []uisnapshot.ResultSection{{Title: "Procedure", Lines: strings.Split(routine.Procedure, "\n")}}
		result.result.Lines = []string{routine.Effect}
		result.result.Footer = "Applies to this task only. File, account and computer access and external actions retain their separate reviews."
	}
	if review, ok := interaction.Preview.(workrun.SpecialistFallbackReview); ok && interaction.Kind == "app_change" {
		result.result.Title = "Use another noid if this one can’t start?"
		result.result.Summary = review.Primary + ", or else " + strings.Join(review.Alternatives, ", ")
		result.result.Preview = nil
		result.result.Fields = []uisnapshot.Field{
			{Label: "Primary", Value: review.Primary},
			{Label: "Alternatives in order", Value: strings.Join(review.Alternatives, ", ")},
			{Label: "Assignment", Value: review.Assignment},
		}
		result.result.Footer = "Applies once to this read-only assignment. Each alternative uses its configured provider."
	}
	if review, ok := interaction.Preview.(workrun.WordsReview); ok && interaction.Kind == "app_change" {
		result.result.Title, result.result.Summary, result.result.Preview = review.Title, "", nil
		result.result.Fields = []uisnapshot.Field{{Label: "Request", Value: fmt.Sprint(interaction.ID)}}
		before := uisnapshot.ResultSection{Title: "What it says now", Collapsible: true}
		for _, change := range review.Changes {
			after := change.After
			if after == "" {
				after = "Left out"
			}
			result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: change.Title, Value: after})
			if change.Before != "" {
				before.Fields = append(before.Fields, uisnapshot.Field{Label: change.Title, Value: change.Before})
			}
		}
		if len(before.Fields) > 0 {
			result.result.Sections = []uisnapshot.ResultSection{before}
		}
		result.result.Footer = review.Effect
	}
	if agreement, ok := interaction.Preview.(workrun.AppAgreement); ok && interaction.Kind == "app_change" && agreement.Action != "" {
		result.result.Title = "Is this follow-up okay?"
		result.result.Summary = strings.ToUpper(agreement.Action[:1]) + agreement.Action[1:] + ": " + agreement.Title
		result.result.Preview = nil
		result.result.Fields = []uisnapshot.Field{{Label: "Request", Value: fmt.Sprint(interaction.ID)}}
		details := uisnapshot.ResultSection{Title: "Limits and delivery details", Collapsible: true}
		for _, line := range agreement.Lines {
			if label, value, ok := strings.Cut(line, ": "); ok {
				if label == "Limits" {
					details.Fields = append(details.Fields, uisnapshot.Field{Label: label, Value: value})
					continue
				}
				result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: label, Value: value})
			} else {
				details.Lines = append(details.Lines, line)
			}
		}
		result.result.Sections = []uisnapshot.ResultSection{details}
		result.result.Footer = "Sending or publishing still needs separate approval."
	}
	if review, ok := interaction.Preview.(workrun.WebAccessReview); ok && interaction.Kind == "web_access" {
		result.result.Title = "Look this up on the web?"
		result.result.Summary = review.Reason
		result.result.Preview = nil
		scope := "Public HTTPS websites, including newly discovered sites"
		if review.Scope == "sites" {
			scope = strings.Join(review.Origins, ", ")
		}
		result.result.Fields = []uisnapshot.Field{{Label: "Web scope", Value: scope}, {Label: "Search service", Value: review.SearchProvider}, {Label: "Shared limits", Value: fmt.Sprintf("%d search requests within %d total web requests", review.MaxSearches, review.MaxRequests)}}
		result.result.Footer = review.Lifetime
	}
	if review, ok := interaction.Preview.(fileaccess.Review); ok && interaction.Kind == "file_access" {
		// the answer covers the folder, not only the file that prompted it.
		result.result.Title = "Read files in “" + filepath.Base(review.Folder) + "”?"
		if review.Access == "write" {
			result.result.Title = "Change files in “" + filepath.Base(review.Folder) + "”?"
		}
		result.result.Summary = tidyPath(review.Folder)
		if name, err := filepath.Rel(review.Folder, review.Path); err == nil && name != "." {
			result.result.Summary += " · for " + name
		}
		result.result.Fields = append(result.result.Fields, uisnapshot.Field{Label: "Folder", Value: review.Folder}, uisnapshot.Field{Label: "Access", Value: review.Access})
		result.result.Lines = []string{review.Reason, review.FullAccessNotice}
		result.result.Footer = "Allow once: /approve once · Save folder: /approve always · Full filesystem: /approve full · Deny: /deny"
	}
	if review, ok := interaction.Preview.(basket.Review); ok {
		result.result.Title = review.Title
		result.result.Summary = review.Text
		result.result.Preview = nil
		result.result.Fields = []uisnapshot.Field{{Label: "Request", Value: fmt.Sprint(interaction.ID)}}
		if review.Asked != "" {
			result.result.Lines = []string{review.Asked}
		}
		result.result.Footer = "Only this is sent, word for word."
	}
	if review, ok := interaction.Preview.(scheduleaccess.Review); ok && interaction.Kind == "schedule_change" && review.Action != "" {
		result.result.Title = map[string]string{"create": "Schedule this?", "edit": "Change this scheduled run?", "pause": "Pause this scheduled run?", "resume": "Resume this scheduled run?", "cancel": "Stop this scheduled run for good?"}[review.Action]
		result.result.Fields = []uisnapshot.Field{{Label: "Request", Value: fmt.Sprint(interaction.ID)}}
		result.result.Summary = review.Title
		for _, line := range review.Lines {
			if when, ok := strings.CutPrefix(line, "When: "); ok {
				result.result.Summary += " · " + when
			}
		}
		result.result.Preview = nil
		result.result.Sections = []uisnapshot.ResultSection{{Lines: review.Lines}}
		result.result.Footer = "Allow once applies to this change. Always allow scheduling lets Noids manage saved tasks until revoked in Settings → Permissions. Task execution keeps its separate file, account and action permissions."
	}
	return result
}

// codeFence shows reviewed file bytes verbatim. The fence is longer than any
// backtick run in the file, so file content cannot close it early.
func codeFence(path, content string) string {
	longest, run := 0, 0
	for _, r := range content {
		if r == '`' {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", max(3, longest+1))
	language := map[string]string{".py": "python", ".js": "javascript", ".sh": "sh", ".json": "json", ".md": "markdown", ".diff": "diff"}[filepath.Ext(path)]
	return fence + language + "\n" + strings.TrimRight(content, "\n") + "\n" + fence
}

// tidyPath writes the home folder as ~, the way people see it.
func tidyPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if rest, ok := strings.CutPrefix(path, home); ok && (rest == "" || rest[0] == filepath.Separator) {
		return "~" + rest
	}
	return path
}
