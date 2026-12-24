package extension

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/robfig/cron/v3"
)

// Plugins are extensions that also declare settings, cards or checks. The
// manifest says everything they add, so it can be read without running code.

// SettingManifest is one typed field the person can change on the plugin's
// page. The app draws the form. Keys belong in permissions.secrets.
type SettingManifest struct {
	Name    string          `json:"name"`
	Label   string          `json:"label"`
	Help    string          `json:"help,omitempty"`
	Type    string          `json:"type"` // text, number, switch or choice
	Default json.RawMessage `json:"default"`
	Choices []string        `json:"choices,omitempty"`
	Minimum *float64        `json:"minimum,omitempty"`
	Maximum *float64        `json:"maximum,omitempty"`
}

// CheckManifest is one tool the app runs by itself, on a schedule or when
// something happens.
type CheckManifest struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Description string          `json:"description,omitempty"`
	Tool        string          `json:"tool"`
	Arguments   json.RawMessage `json:"arguments,omitempty"`
	Schedule    string          `json:"schedule,omitempty"` // five-field cron, in the computer's time zone
	// On runs it when something happens instead (see Events). Its tool is given
	// {"event": the name, "items": [each new thing, in full]}.
	On      string `json:"on,omitempty"`
	Minutes int    `json:"minutes,omitempty"` // how long before a meeting; 15 unless set
}

// Events are what a check can wait for, in words that follow "Runs ".
var Events = map[string]string{
	"new_mail":       "when new mail arrives",
	"before_meeting": "before a meeting",
	"reply":          "after each chat reply",
	"task_done":      "when a scheduled task finishes",
}

// eventContent says what each event hands over, for the review.
var eventContent = map[string]string{
	"new_mail":       "every new email in full",
	"before_meeting": "each meeting's details as it is about to start",
	"reply":          "every chat message you send and the reply to it",
	"task_done":      "the result of each scheduled task",
}

// Lead is how long before a meeting the check runs.
func (c CheckManifest) Lead() time.Duration {
	if c.Minutes > 0 {
		return time.Duration(c.Minutes) * time.Minute
	}
	return 15 * time.Minute
}

// When says in words what starts an event check.
func (c CheckManifest) When() string {
	if c.On == "before_meeting" {
		return fmt.Sprintf("Runs %d minutes before a meeting", int(c.Lead()/time.Minute))
	}
	return "Runs " + Events[c.On]
}

// EventNote says what the event checks are given, for the review.
func EventNote(checks []CheckManifest) string {
	var given []string
	for _, check := range checks {
		if content := eventContent[check.On]; content != "" && !slices.Contains(given, content) {
			given = append(given, content)
		}
	}
	if len(given) == 0 {
		return ""
	}
	return " It is given " + strings.Join(given, "; and ") + "."
}

const (
	maximumSettings    = 16
	maximumChecks      = 8
	maximumSettingText = 500
	minimumCheckGap    = 5 * time.Minute
)

// cardParameters is the fixed shape of a card tool that has no program: its
// arguments are the card.
const cardParameters = `{"type":"object","properties":{"title":{"type":"string","minLength":1,"maxLength":200},"detail":{"type":"string","maxLength":240,"description":"One short line under the title"},"body":{"type":"string","maxLength":1200,"description":"Longer Markdown, folded away"},"until":{"type":"string","description":"RFC3339 with offset. The card disappears then; default one week"},"remove":{"type":"string","description":"The id of a card to take away, instead of showing one. With no fields at all, the tool lists the cards it shows now"}},"additionalProperties":false}`

// CardOnly reports a tool whose arguments are the card it shows. It runs no
// program, so it needs neither a sandbox nor a review.
func (t ToolManifest) CardOnly() bool { return t.Cards && len(t.Command) == 0 }

func validatePlugin(manifest Manifest) error {
	if len(manifest.Settings) > maximumSettings || len(manifest.Checks) > maximumChecks {
		return fmt.Errorf("an extension may declare at most %d settings and %d checks", maximumSettings, maximumChecks)
	}
	names := map[string]bool{}
	for _, setting := range manifest.Settings {
		if !toolNamePattern.MatchString(setting.Name) || names[setting.Name] {
			return fmt.Errorf("extension setting %q needs a unique lower-case name", setting.Name)
		}
		names[setting.Name] = true
		if strings.TrimSpace(setting.Label) == "" || len(setting.Label) > 128 || len(setting.Help) > 512 {
			return fmt.Errorf("extension setting %q needs a label of at most 128 bytes", setting.Name)
		}
		if setting.Type == "choice" && (len(setting.Choices) < 2 || len(setting.Choices) > 16) || setting.Type != "choice" && len(setting.Choices) > 0 {
			return fmt.Errorf("extension setting %q needs 2-16 choices, and only when its type is choice", setting.Name)
		}
		if _, err := setting.Parse(setting.Default); err != nil {
			return fmt.Errorf("extension setting %q default: %w", setting.Name, err)
		}
	}
	names = map[string]bool{}
	for _, check := range manifest.Checks {
		if !toolNamePattern.MatchString(check.Name) || names[check.Name] {
			return fmt.Errorf("extension check %q needs a unique lower-case name", check.Name)
		}
		names[check.Name] = true
		if strings.TrimSpace(check.Title) == "" || len(check.Title) > 128 || len(check.Description) > 512 {
			return fmt.Errorf("extension check %q needs a title of at most 128 bytes", check.Name)
		}
		index := slices.IndexFunc(manifest.Tools, func(tool ToolManifest) bool { return tool.Name == check.Tool })
		if index < 0 || len(manifest.Tools[index].Command) == 0 || manifest.Tools[index].Screen {
			return fmt.Errorf("extension check %q must run one of its own tools that has a program and draws no page", check.Name)
		}
		if check.On != "" {
			if Events[check.On] == "" || check.Schedule != "" || len(check.Arguments) > 0 {
				return fmt.Errorf("extension check %q needs either a schedule or one event (new_mail, before_meeting, reply or task_done) without arguments", check.Name)
			}
			if check.Minutes != 0 && (check.On != "before_meeting" || check.Minutes < 5 || check.Minutes > 1440) {
				return fmt.Errorf("extension check %q minutes is 5-1440, for before_meeting only", check.Name)
			}
			if err := manifest.Tools[index].ValidateArguments(json.RawMessage(`{"event":"` + check.On + `","items":[{}]}`)); err != nil {
				return fmt.Errorf("extension check %q: its tool must accept {event, items}: %w", check.Name, err)
			}
			continue
		}
		if err := manifest.Tools[index].ValidateArguments(check.ToolArguments()); err != nil {
			return fmt.Errorf("extension check %q arguments: %w", check.Name, err)
		}
		if err := validateSchedule(check.Schedule); err != nil {
			return fmt.Errorf("extension check %q schedule: %w", check.Name, err)
		}
	}
	return validateScreens(manifest)
}

func validateSchedule(value string) error {
	schedule, err := cron.ParseStandard(value)
	if err != nil || strings.HasPrefix(strings.TrimSpace(value), "@") || strings.Contains(value, "TZ=") {
		return errors.New("must be a five-field cron time such as 0 7 * * *")
	}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for range 300 {
		next := schedule.Next(at)
		if next.IsZero() {
			break
		}
		if next.Sub(at) < minimumCheckGap && at.Second() == 0 && at != time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) {
			return errors.New("must be at least five minutes apart")
		}
		at = next
	}
	return nil
}

// ToolArguments are the check's fixed arguments, or an empty object.
func (c CheckManifest) ToolArguments() json.RawMessage {
	if len(c.Arguments) == 0 {
		return json.RawMessage(`{}`)
	}
	return c.Arguments
}

// Due reports whether a check switched on or last run at since should run now.
// Time spent closed is caught up with one run.
func (c CheckManifest) Due(since, now time.Time) bool {
	schedule, err := cron.ParseStandard(c.Schedule)
	return err == nil && !schedule.Next(since.In(now.Location())).After(now)
}

// Next is the first run after now.
func (c CheckManifest) Next(now time.Time) time.Time {
	schedule, err := cron.ParseStandard(c.Schedule)
	if err != nil {
		return time.Time{}
	}
	return schedule.Next(now)
}

// Parse checks one value against the setting's type.
func (s SettingManifest) Parse(raw json.RawMessage) (any, error) {
	var value any
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil {
		return nil, errors.New("a value is required")
	}
	switch s.Type {
	case "switch":
		if on, ok := value.(bool); ok {
			return on, nil
		}
		return nil, errors.New("must be on or off")
	case "number":
		number, ok := value.(float64)
		if !ok {
			return nil, errors.New("must be a number")
		}
		if s.Minimum != nil && number < *s.Minimum || s.Maximum != nil && number > *s.Maximum {
			return nil, errors.New("is outside the allowed range" + s.bounds())
		}
		return number, nil
	case "text", "choice":
		text, ok := value.(string)
		if !ok || !utf8.ValidString(text) || len(text) > maximumSettingText || strings.ContainsAny(text, "\r\n\x00") {
			return nil, fmt.Errorf("must be one line of at most %d bytes", maximumSettingText)
		}
		if s.Type == "choice" && !slices.Contains(s.Choices, text) {
			return nil, errors.New("must be one of the listed choices")
		}
		return text, nil
	}
	return nil, errors.New("type must be text, number, switch or choice")
}

func (s SettingManifest) bounds() string {
	switch {
	case s.Minimum != nil && s.Maximum != nil:
		return fmt.Sprintf(" (%g to %g)", *s.Minimum, *s.Maximum)
	case s.Minimum != nil:
		return fmt.Sprintf(" (at least %g)", *s.Minimum)
	case s.Maximum != nil:
		return fmt.Sprintf(" (at most %g)", *s.Maximum)
	}
	return ""
}

// SettingValues joins what the person chose with the defaults. A saved value
// an update no longer accepts falls back to the default.
func (m Manifest) SettingValues(saved map[string]json.RawMessage) map[string]any {
	values := map[string]any{}
	for _, setting := range m.Settings {
		value, err := setting.Parse(saved[setting.Name])
		if err != nil {
			value, _ = setting.Parse(setting.Default)
		}
		values[setting.Name] = value
	}
	return values
}

// SettingsNote tells the assistant the current settings.
func (m Manifest) SettingsNote(values map[string]any) string {
	if len(m.Settings) == 0 {
		return ""
	}
	var lines []string
	for _, setting := range m.Settings {
		value := fmt.Sprint(values[setting.Name])
		if on, ok := values[setting.Name].(bool); ok {
			value = map[bool]string{true: "on", false: "off"}[on]
		}
		lines = append(lines, "- "+setting.Label+": "+value)
	}
	return "The person's settings for it:\n" + strings.Join(lines, "\n")
}

//go:embed builtin
var builtinFiles embed.FS

// Builtins are the app's own plugins. They ship inside the program, use only
// guidance and card tools without a program, and are on unless switched off.
func Builtins() ([]Installed, error) {
	list, err := builtinFeatures()
	if err != nil {
		return nil, err
	}
	var result []Installed
	for _, item := range list {
		result = append(result, item.installed)
	}
	return result, nil
}

func loadBuiltins() ([]Installed, error) {
	entries, err := builtinFiles.ReadDir("builtin")
	if err != nil {
		return nil, err
	}
	var result []Installed
	for _, entry := range entries {
		root := path.Join("builtin", entry.Name())
		data, err := builtinFiles.ReadFile(path.Join(root, manifestName))
		if err != nil {
			return nil, err
		}
		var manifest Manifest
		if err := json.Unmarshal(data, &manifest); err != nil {
			return nil, err
		}
		plain := manifest
		plain.Words, plain.Covers = nil, nil
		if err := validateManifest(plain); err != nil {
			return nil, err
		}
		for _, tool := range manifest.Tools {
			if !tool.CardOnly() {
				return nil, fmt.Errorf("built-in plugin %q may not run a program", manifest.ID)
			}
		}
		if manifest.ID != entry.Name() {
			return nil, fmt.Errorf("built-in plugin folder %q does not match its id", entry.Name())
		}
		hash, err := builtinHash(root)
		if err != nil {
			return nil, err
		}
		result = append(result, Installed{Manifest: manifest, Root: root, Hash: hash, Builtin: true})
	}
	return result, nil
}

// IsBuiltin reports whether an id belongs to one of the app's own plugins.
func IsBuiltin(id string) bool {
	_, err := builtinFiles.ReadFile(path.Join("builtin", id, manifestName))
	return err == nil
}

func builtinHash(root string) (string, error) {
	var names []string
	if err := fs.WalkDir(builtinFiles, root, func(name string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			names = append(names, name)
		}
		return err
	}); err != nil {
		return "", err
	}
	sort.Strings(names)
	digest := sha256.New()
	for _, name := range names {
		data, err := builtinFiles.ReadFile(name)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(digest, "%s\x00%d\x00", name, len(data))
		digest.Write(data)
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// resource reads one declared text file of an installed or built-in bundle.
func (i Installed) resource(name string) ([]byte, error) {
	if i.Builtin {
		return builtinFiles.ReadFile(path.Join(i.Root, name))
	}
	return readResource(i.Root, name)
}

// Broken is an installed bundle that cannot be used, with the reason.
type Broken struct{ ID, Problem string }
