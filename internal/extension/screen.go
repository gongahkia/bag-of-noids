package extension

import (
	"fmt"
	"slices"
	"strings"
)

// Plugins can add pages and buttons to the app, but not interface code. The
// manifest says where each one goes; a screen tool answers with plain data
// (plugins.ParseScreen) and the app draws it with its own components.

// PageManifest is a page the ☰ menu lists. Its tool draws it and answers
// every control on it.
type PageManifest struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Tool        string `json:"tool"`
}

// ButtonManifest is a button in the message box (it receives the draft) or
// under a reply (it receives that reply).
type ButtonManifest struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Icon  string `json:"icon,omitempty"`
	Place string `json:"place"` // composer or reply
	Tool  string `json:"tool"`
}

const (
	maximumPages   = 3
	maximumButtons = 4
	// MaximumScreenText bounds the draft or reply handed to a screen tool.
	MaximumScreenText = 32 << 10
)

// ScreenIcons are the app icons a plugin may choose from.
var ScreenIcons = []string{"book-open", "bookmark", "brain", "calendar-days", "camera", "chart-no-axes-combined", "check", "clock", "code", "file-text", "folder", "globe", "image", "lightbulb", "link", "list-checks", "mail", "message-circle", "mic", "notebook-pen", "pencil", "play", "presentation", "puzzle", "quote", "refresh-cw", "search", "shield-check", "star", "table", "workflow"}

// screenParameters is what the app sends every screen tool. The person's own
// settings arrive beside it as "settings", as for any tool.
const screenParameters = `{"type":"object","properties":{"event":{"type":"string","enum":["open","change","press"],"description":"open draws a page; change and press come from a control on it, or a button"},"name":{"type":"string","maxLength":64,"description":"The page or button"},"item":{"type":"string","maxLength":64,"description":"The control's id"},"value":{"type":["string","boolean"],"description":"What a switch, choice or field now says"},"draft":{"type":"string","description":"The message box's text, for a composer button"},"reply":{"type":"string","description":"The reply's text, for a reply button"}},"required":["event"],"additionalProperties":false}`

func validateScreens(manifest Manifest) error {
	if len(manifest.Pages) > maximumPages || len(manifest.Buttons) > maximumButtons {
		return fmt.Errorf("an extension may add at most %d pages and %d buttons", maximumPages, maximumButtons)
	}
	names, used := map[string]bool{}, map[string]bool{}
	check := func(kind, name, label, icon, tool string) error {
		if !toolNamePattern.MatchString(name) || names[name] {
			return fmt.Errorf("extension %s %q needs a unique lower-case name", kind, name)
		}
		names[name] = true
		if strings.TrimSpace(label) == "" || len([]rune(label)) > 40 || strings.ContainsAny(label, "\r\n\t\x00") {
			return fmt.Errorf("extension %s %q needs a one-line title of at most 40 characters", kind, name)
		}
		if icon != "" && !slices.Contains(ScreenIcons, icon) {
			return fmt.Errorf("extension %s %q icon must be one of: %s", kind, name, strings.Join(ScreenIcons, ", "))
		}
		if !slices.ContainsFunc(manifest.Tools, func(item ToolManifest) bool { return item.Name == tool && item.Screen }) {
			return fmt.Errorf("extension %s %q must name one of its own tools with screen:true", kind, name)
		}
		used[tool] = true
		return nil
	}
	for _, page := range manifest.Pages {
		if err := check("page", page.Name, page.Title, page.Icon, page.Tool); err != nil {
			return err
		}
		if len(page.Description) > 240 {
			return fmt.Errorf("extension page %q description must be at most 240 bytes", page.Name)
		}
	}
	for _, button := range manifest.Buttons {
		if err := check("button", button.Name, button.Label, button.Icon, button.Tool); err != nil {
			return err
		}
		if button.Place != "composer" && button.Place != "reply" {
			return fmt.Errorf("extension button %q place must be composer or reply", button.Name)
		}
	}
	for _, tool := range manifest.Tools {
		if tool.Screen && (tool.Cards || len(tool.Command) == 0) {
			return fmt.Errorf("extension tool %q draws a screen, so it needs a program and no cards flag; its answer can carry cards", tool.Name)
		}
		if tool.Screen && !used[tool.Name] {
			return fmt.Errorf("extension tool %q draws a screen but no page or button uses it", tool.Name)
		}
	}
	return nil
}

// ScreenNote says what the pages and buttons do, for the review before install.
func (m Manifest) ScreenNote() string {
	var parts []string
	for _, page := range m.Pages {
		parts = append(parts, "a page in the menu, “"+page.Title+"”")
	}
	sees := map[string]bool{}
	for _, button := range m.Buttons {
		where := "the message box"
		if button.Place == "reply" {
			where = "each reply"
		}
		parts = append(parts, "a button by "+where+", “"+button.Label+"”")
		sees[button.Place] = true
	}
	if len(parts) == 0 {
		return ""
	}
	note := " It adds " + strings.Join(parts, "; ") + ". Opening or pressing these runs its code without asking again."
	switch {
	case sees["composer"] && sees["reply"]:
		note += " Its buttons are given the message you are writing or the reply you press them on."
	case sees["composer"]:
		note += " Its button is given the message you are writing."
	case sees["reply"]:
		note += " Its button is given the reply you press it on."
	}
	return note
}
