package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Screen is what a screen tool answers. It is data only: every item names one
// of the app's own components, so a plugin's page looks like the rest of the
// app whatever its author wrote.
type Screen struct {
	Message string     `json:"message,omitempty"` // one line, shown briefly
	Page    *Page      `json:"page,omitempty"`
	Draft   *string    `json:"draft,omitempty"` // replaces the message box's text; never sends
	Cards   []CardData `json:"cards,omitempty"` // shown among the follow-ups
}

type Page struct {
	Note     string    `json:"note,omitempty"` // Markdown under the title
	Sections []Section `json:"sections"`
}

type Section struct {
	Title string `json:"title,omitempty"`
	Note  string `json:"note,omitempty"`
	Items []Item `json:"items"`
}

// CardData is a card as a plugin writes it.
type CardData struct {
	ID     string    `json:"id,omitempty"`
	Title  string    `json:"title"`
	Detail string    `json:"detail,omitempty"`
	Body   string    `json:"body,omitempty"`
	Until  time.Time `json:"until,omitzero"`
}

// Item is one component. Which fields it takes depends on its type; see
// itemFields.
type Item struct {
	Type    string     `json:"type"`
	ID      string     `json:"id,omitempty"`
	Title   string     `json:"title,omitempty"`
	Detail  string     `json:"detail,omitempty"`
	Body    string     `json:"body,omitempty"`
	Icon    string     `json:"icon,omitempty"`
	Status  string     `json:"status,omitempty"`
	Tone    string     `json:"tone,omitempty"`
	Value   string     `json:"value,omitempty"`
	Hint    string     `json:"hint,omitempty"`
	Confirm string     `json:"confirm,omitempty"`
	On      *bool      `json:"on,omitempty"`
	Amount  *float64   `json:"amount,omitempty"`
	Choices []string   `json:"choices,omitempty"`
	Columns []string   `json:"columns,omitempty"`
	Rows    [][]string `json:"rows,omitempty"`
}

// itemFields lists the fields each component takes; the first group must be
// present.
var itemFields = map[string]struct{ needs, takes []string }{
	"text":     {[]string{"body"}, nil},
	"row":      {[]string{"title"}, []string{"detail", "icon", "value", "status", "tone"}},
	"button":   {[]string{"id", "title"}, []string{"detail", "icon", "tone", "confirm"}},
	"switch":   {[]string{"id", "title", "on"}, []string{"detail", "icon"}},
	"choice":   {[]string{"id", "title", "choices", "value"}, []string{"detail", "icon"}},
	"field":    {[]string{"id", "title"}, []string{"detail", "value", "hint"}},
	"card":     {[]string{"title"}, []string{"detail", "body"}},
	"progress": {[]string{"title", "amount"}, []string{"detail"}},
	"table":    {[]string{"columns", "rows"}, nil},
}

const (
	maxSections  = 12
	maxItems     = 60 // over the whole page
	maxChoices   = 24
	maxColumns   = 6
	maxRows      = 50
	maxCell      = 120
	maxPageText  = 4000
	maxFieldText = 2000
	maxDraft     = 32 << 10
)

var itemID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,63}$`)

const screenShape = `{"message"?,"page"?:{"note"?,"sections":[{"title"?,"note"?,"items":[…]}]},"draft"?,"cards"?}`

// ParseScreen checks a screen tool's answer. An unknown component, field or
// value is an error that says what to change, so a page is never half drawn.
func ParseScreen(content string, icons []string, now time.Time) (Screen, error) {
	var screen Screen
	decoder := json.NewDecoder(strings.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&screen); err != nil {
		return Screen{}, fmt.Errorf("a screen tool's content must be JSON like %s: %w", screenShape, err)
	}
	if decoder.More() {
		return Screen{}, errors.New("a screen tool's content must be one JSON object")
	}
	if screen.Message == "" && screen.Page == nil && screen.Draft == nil && len(screen.Cards) == 0 {
		return Screen{}, fmt.Errorf("a screen tool must answer with a message, a page, a draft or cards: %s", screenShape)
	}
	screen.Message = plain(screen.Message, maxDetail, false)
	if screen.Draft != nil && len(*screen.Draft) > maxDraft {
		return Screen{}, errors.New("draft must be at most 32 KiB")
	}
	if len(screen.Cards) > maxCards {
		return Screen{}, fmt.Errorf("at most %d cards", maxCards)
	}
	for _, card := range screen.Cards {
		if strings.TrimSpace(card.Title) == "" {
			return Screen{}, errors.New("every card needs a title")
		}
	}
	if screen.Page == nil {
		return screen, nil
	}
	page := screen.Page
	page.Note = plain(page.Note, maxPageText, true)
	if len(page.Sections) > maxSections {
		return Screen{}, fmt.Errorf("a page has at most %d sections", maxSections)
	}
	total, ids := 0, map[string]bool{}
	for i := range page.Sections {
		section := &page.Sections[i]
		section.Title, section.Note = plain(section.Title, maxTitle, false), plain(section.Note, maxDetail, false)
		if section.Items == nil {
			section.Items = []Item{}
		}
		if total += len(section.Items); total > maxItems {
			return Screen{}, fmt.Errorf("a page has at most %d items", maxItems)
		}
		for j := range section.Items {
			if err := section.Items[j].check(icons, ids); err != nil {
				return Screen{}, fmt.Errorf("section %d item %d: %w", i+1, j+1, err)
			}
		}
	}
	return screen, nil
}

func (i *Item) check(icons []string, ids map[string]bool) error {
	spec, known := itemFields[i.Type]
	if !known {
		names := make([]string, 0, len(itemFields))
		for name := range itemFields {
			names = append(names, name)
		}
		slices.Sort(names)
		return fmt.Errorf("type %q is not one of %s", i.Type, strings.Join(names, ", "))
	}
	present := map[string]bool{"id": i.ID != "", "title": strings.TrimSpace(i.Title) != "", "detail": i.Detail != "", "body": strings.TrimSpace(i.Body) != "", "icon": i.Icon != "", "status": i.Status != "", "tone": i.Tone != "", "value": i.Value != "", "hint": i.Hint != "",
		"confirm": i.Confirm != "", "on": i.On != nil, "amount": i.Amount != nil, "choices": len(i.Choices) > 0, "columns": len(i.Columns) > 0, "rows": i.Rows != nil}
	for _, name := range spec.needs {
		if !present[name] {
			return fmt.Errorf("%s needs %s", i.Type, name)
		}
	}
	for name, has := range present {
		if has && !slices.Contains(spec.needs, name) && !slices.Contains(spec.takes, name) {
			return fmt.Errorf("%s does not take %s", i.Type, name)
		}
	}
	if i.ID != "" {
		if !itemID.MatchString(i.ID) || ids[i.ID] {
			return fmt.Errorf("id %q must be unique on the page: letters, digits and _ . : -", i.ID)
		}
		ids[i.ID] = true
	}
	if i.Icon != "" && !slices.Contains(icons, i.Icon) {
		return fmt.Errorf("icon %q is not one of the app's plugin icons: %s", i.Icon, strings.Join(icons, ", "))
	}
	if i.Status != "" && i.Status != "on" && i.Status != "off" && i.Status != "warn" {
		return errors.New("status must be on, off or warn")
	}
	if i.Tone != "" && i.Tone != "danger" && !(i.Type == "row" && i.Tone == "done") {
		return errors.New("tone must be danger, or done for a row")
	}
	i.Title, i.Detail, i.Hint, i.Confirm = plain(i.Title, maxTitle, false), plain(i.Detail, maxDetail, false), plain(i.Hint, maxDetail, false), plain(i.Confirm, maxDetail, false)
	i.Body = plain(i.Body, maxPageText, true)
	if i.Type == "row" {
		i.Value = plain(i.Value, maxCell, false)
	}
	if len(i.Value) > maxFieldText {
		return fmt.Errorf("value must be at most %d bytes", maxFieldText)
	}
	if i.Type == "choice" {
		if len(i.Choices) < 2 || len(i.Choices) > maxChoices || !slices.Contains(i.Choices, i.Value) {
			return fmt.Errorf("choice needs 2-%d choices, and value must be one of them", maxChoices)
		}
		for _, choice := range i.Choices {
			if choice == "" || choice != plain(choice, maxCell, false) {
				return fmt.Errorf("each choice must be one line of at most %d characters", maxCell)
			}
		}
	}
	if i.Amount != nil && (math.IsNaN(*i.Amount) || *i.Amount < 0 || *i.Amount > 1) {
		return errors.New("amount must be between 0 and 1")
	}
	if i.Type == "table" {
		if len(i.Columns) > maxColumns || len(i.Rows) > maxRows {
			return fmt.Errorf("a table has at most %d columns and %d rows", maxColumns, maxRows)
		}
		for index := range i.Columns {
			i.Columns[index] = plain(i.Columns[index], maxCell, false)
		}
		for _, row := range i.Rows {
			if len(row) != len(i.Columns) {
				return errors.New("every table row needs one cell per column")
			}
			for index := range row {
				row[index] = plain(row[index], maxCell, false)
			}
		}
	}
	return nil
}
