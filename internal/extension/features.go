package extension

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// The app's own features are plugins too. Each one's manifest names the
// instructions it gives the assistant (words) and the app's tools that belong
// to it (covers). A person, or the assistant after a review, can switch one
// off, rewrite its words or add to them while the app runs. Approvals, saved
// passwords and this undo history are not features and cannot be changed here.

// WordsManifest is one text a built-in feature gives the assistant. The app
// decides where it goes; anyone may change what it says.
type WordsManifest struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	File  string `json:"file"`
}

// MaximumWords is the most one changed text may hold.
const MaximumWords = 12 << 10

// Tweak is what was changed in one built-in feature.
type Tweak struct {
	// Texts holds rewritten words by name. An empty one leaves that text out.
	Texts map[string]string `json:"texts,omitempty"`
	// Added is said as well as the feature's own words.
	Added string `json:"added,omitempty"`
}

func (t Tweak) Empty() bool { return len(t.Texts) == 0 && t.Added == "" }

// Text is one of a feature's texts as it ships.
type Text struct{ Name, Title, Original string }

type feature struct {
	installed Installed
	texts     []Text
}

var builtinFeatures = sync.OnceValues(func() ([]feature, error) {
	builtins, err := loadBuiltins()
	if err != nil {
		return nil, err
	}
	var result []feature
	for _, item := range builtins {
		value := feature{installed: item}
		sources := slices.Clone(item.Manifest.Words)
		for _, prompt := range item.Manifest.Prompts {
			sources = append(sources, WordsManifest{Name: promptName(prompt), Title: "What it does", File: prompt})
		}
		for _, source := range sources {
			data, err := item.resource(source.File)
			if err != nil {
				return nil, fmt.Errorf("built-in plugin %q: %w", item.Manifest.ID, err)
			}
			value.texts = append(value.texts, Text{source.Name, source.Title, strings.TrimSpace(string(data))})
		}
		result = append(result, value)
	}
	return result, nil
})

func findFeature(id string) *feature {
	list, _ := builtinFeatures()
	for i := range list {
		if list[i].installed.Manifest.ID == id {
			return &list[i]
		}
	}
	return nil
}

// Texts lists the words a built-in feature ships with.
func Texts(id string) []Text {
	if found := findFeature(id); found != nil {
		return slices.Clone(found.texts)
	}
	return nil
}

// CleanTweak checks a change before it is kept, and drops texts that say what
// the feature says anyway.
func CleanTweak(id string, tweak Tweak) (Tweak, error) {
	found := findFeature(id)
	if found == nil {
		return Tweak{}, errors.New("only the app's own features have words to change here; change an added plugin by sending a new version")
	}
	result := Tweak{Texts: map[string]string{}, Added: strings.TrimSpace(tweak.Added)}
	for name, text := range tweak.Texts {
		index := slices.IndexFunc(found.texts, func(item Text) bool { return item.Name == name })
		if index < 0 {
			return Tweak{}, fmt.Errorf("%s has no text called %q", found.installed.Manifest.Name, name)
		}
		if text = strings.TrimSpace(text); text != found.texts[index].Original {
			result.Texts[name] = text
		}
	}
	for text := range maps.Values(result.Texts) {
		if err := checkWords(text); err != nil {
			return Tweak{}, err
		}
	}
	return result, checkWords(result.Added)
}

func checkWords(text string) error {
	if len(text) > MaximumWords || !utf8.ValidString(text) || strings.ContainsFunc(text, func(r rune) bool { return r < ' ' && r != '\n' && r != '\t' || r == 0x7f }) {
		return fmt.Errorf("words must be plain text of at most %d KiB", MaximumWords>>10)
	}
	return nil
}

// Features is how the app's own features stand for one request. The zero
// value has every feature on, saying what it ships with.
type Features struct {
	off    map[string]bool
	tweaks map[string]Tweak
}

// NewFeatures joins what is switched off with what was changed.
func NewFeatures(off func(id string) bool, tweaks map[string]Tweak) Features {
	result := Features{off: map[string]bool{}, tweaks: tweaks}
	list, _ := builtinFeatures()
	for _, item := range list {
		if id := item.installed.Manifest.ID; off(id) {
			result.off[id] = true
		}
	}
	return result
}

func (f Features) On(id string) bool { return !f.off[id] }

// Text is what a feature says now: nothing when it is off.
func (f Features) Text(id, name string) string {
	if f.off[id] {
		return ""
	}
	if text, changed := f.tweaks[id].Texts[name]; changed {
		return text
	}
	if found := findFeature(id); found != nil {
		for _, text := range found.texts {
			if text.Name == name {
				return text.Original
			}
		}
	}
	return ""
}

// Guidance is what a feature says through its prompts, which the app places
// together instead of at a spot of their own.
func (f Features) Guidance(manifest Manifest) string {
	var parts []string
	for _, prompt := range manifest.Prompts {
		if text := f.Text(manifest.ID, promptName(prompt)); text != "" {
			parts = append(parts, "Plugin "+manifest.ID+":\n"+text)
		}
	}
	return strings.Join(parts, "\n\n")
}

func promptName(file string) string { return strings.TrimSuffix(path.Base(file), path.Ext(file)) }

// Rewritten lists every changed text of the features that are on, by
// "feature/text", for prompts too short to hold the originals.
func (f Features) Rewritten(placed ...string) string {
	var parts []string
	list, _ := builtinFeatures()
	for _, item := range list {
		id := item.installed.Manifest.ID
		for _, text := range item.texts {
			if now, changed := f.tweaks[id].Texts[text.Name]; changed && now != "" && f.On(id) && len(item.installed.Manifest.Prompts) == 0 && !slices.Contains(placed, id+"/"+text.Name) {
				parts = append(parts, text.Title+": "+now)
			}
		}
	}
	return strings.Join(parts, "\n")
}

// Changed reports that a text no longer says what it ships with.
func (f Features) Changed(id, name string) bool {
	_, changed := f.tweaks[id].Texts[name]
	return changed || f.off[id]
}

// AddedTo is what was added to one feature that is on.
func (f Features) AddedTo(id string) string {
	if f.off[id] {
		return ""
	}
	return f.tweaks[id].Added
}

// Added is what was added to every feature that is on.
func (f Features) Added() string {
	var parts []string
	list, _ := builtinFeatures()
	for _, item := range list {
		if text := f.AddedTo(item.installed.Manifest.ID); text != "" {
			parts = append(parts, item.installed.Manifest.Name+": "+text)
		}
	}
	return strings.Join(parts, "\n")
}

// Hides reports the feature that is off and owns this tool, if any.
func (f Features) Hides(tool string) (string, bool) {
	list, _ := builtinFeatures()
	for _, item := range list {
		if id := item.installed.Manifest.ID; f.off[id] && item.installed.Manifest.covers(tool) {
			return id, true
		}
	}
	return "", false
}

func (m Manifest) covers(tool string) bool {
	return slices.ContainsFunc(m.Covers, func(pattern string) bool {
		prefix, open := strings.CutSuffix(pattern, "*")
		return pattern == tool || open && strings.HasPrefix(tool, prefix)
	})
}
