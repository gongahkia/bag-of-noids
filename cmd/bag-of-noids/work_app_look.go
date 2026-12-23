package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

// The look of the person's own noid (the character above the chat). The web app
// keeps it in avatar.json and names the file in BAG_OF_NOIDS_LOOK_FILE; beside
// it, look-options.json lists every shape, finish, pair of eyes and way of
// moving a noid can be drawn with (written from web/public/noid-look.mjs at
// start). The model reads both through the look topic, decides what fits the
// request and saves a look here; the web app sees the file change and redraws it.

type lookOption struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	GoesWith string `json:"goes_with,omitempty"`
}

type lookOptions struct {
	Choices    map[string][]lookOption `json:"choices"`
	Colors     []lookOption            `json:"colors"`
	Default    map[string]string       `json:"default"`
	NameLength int                     `json:"name_length"`
}

var lookHex = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func lookFiles() (look, options string, err error) {
	look = strings.TrimSpace(os.Getenv("BAG_OF_NOIDS_LOOK_FILE"))
	if look == "" || !filepath.IsAbs(look) {
		return "", "", errors.New("the noid can only be changed from the Bag of Noids app")
	}
	return look, filepath.Join(filepath.Dir(look), "look-options.json"), nil
}

func readLookOptions(path string) (lookOptions, error) {
	var options lookOptions
	data, err := os.ReadFile(path)
	if err != nil {
		return options, errors.New("the look's options are not available yet; reload Bag of Noids and try again")
	}
	if err := json.Unmarshal(data, &options); err != nil || len(options.Choices) == 0 || options.Default == nil {
		return options, errors.New("the look's options could not be read")
	}
	return options, nil
}

// The saved file, kept whole so the icon record the web app writes survives.
func readLookFile(path string, options lookOptions) (map[string]any, map[string]string, error) {
	saved := map[string]any{}
	look := map[string]string{}
	for key, value := range options.Default {
		look[key] = value
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	if err == nil {
		if json.Unmarshal(data, &saved) != nil {
			saved = map[string]any{}
		}
		if values, ok := saved["look"].(map[string]any); ok {
			for key, value := range values {
				if text, ok := value.(string); ok {
					look[key] = text
				}
			}
		}
	}
	return saved, look, nil
}

func lookIDs(list []lookOption) []string {
	ids := make([]string, len(list))
	for i, option := range list {
		ids[i] = option.ID
	}
	return ids
}

func (c appController) inspectLook() (any, error) {
	lookPath, optionsPath, err := lookFiles()
	if err != nil {
		return nil, err
	}
	options, err := readLookOptions(optionsPath)
	if err != nil {
		return nil, err
	}
	_, look, err := readLookFile(lookPath, options)
	if err != nil {
		return nil, err
	}
	return map[string]any{"current": look, "options": options,
		"note": "color and accent may be any #rrggbb as well as the listed ones."}, nil
}

// cleanLook keeps a look to what can be drawn.
func cleanLook(options lookOptions, patch map[string]string) (map[string]string, error) {
	clean := map[string]string{}
	for key, value := range patch {
		value = strings.TrimSpace(value)
		switch {
		case key == "name":
			value = strings.Join(strings.Fields(value), " ")
			if value == "" || strings.ContainsAny(value, "<>") || utf8.RuneCountInString(value) > max(options.NameLength, 1) {
				return nil, fmt.Errorf("the name must be plain text of at most %d characters", options.NameLength)
			}
		case key == "color" || key == "accent":
			value = strings.ToLower(value)
			if !lookHex.MatchString(value) {
				return nil, fmt.Errorf("%s must be a colour like #3d6bff", key)
			}
		default:
			list, ok := options.Choices[key]
			if !ok {
				return nil, fmt.Errorf("a noid has no %q; inspect topic look for its fields", key)
			}
			if ids := lookIDs(list); !slices.Contains(ids, value) {
				return nil, fmt.Errorf("%s %q is not available; choose one of %s", key, value, strings.Join(ids, ", "))
			}
		}
		clean[key] = value
	}
	return clean, nil
}

func (c appController) prepareLook(change workrun.AppChange) (workrun.AppMutation, error) {
	lookPath, optionsPath, err := lookFiles()
	if err != nil {
		return workrun.AppMutation{}, err
	}
	options, err := readLookOptions(optionsPath)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	var patch map[string]string
	if err := workrun.DecodeAppArguments(change.Value, &patch); err != nil {
		return workrun.AppMutation{}, errors.New("give the look's fields as text, for example {\"shape\":\"star\",\"color\":\"#3d6bff\"}")
	}
	if len(patch) == 0 {
		return workrun.AppMutation{}, errors.New("choose at least one thing to change about the look")
	}
	clean, err := cleanLook(options, patch)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	_, before, err := readLookFile(lookPath, options)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	changed := []string{}
	for _, key := range slices.Sorted(func(yield func(string) bool) {
		for key := range clean {
			if !yield(key) {
				return
			}
		}
	}) {
		if before[key] != clean[key] {
			changed = append(changed, key+": "+clean[key])
		}
	}
	summary := "The noid already looks like that."
	if len(changed) > 0 {
		summary = "Noid changed (" + strings.Join(changed, ", ") + ")."
	}
	return workrun.AppMutation{Summary: summary, Preview: map[string]any{"before": before, "change": clean}, Apply: func(ctx context.Context) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		saved, look, err := readLookFile(lookPath, options)
		if err != nil {
			return nil, err
		}
		for key, value := range clean {
			look[key] = value
		}
		saved["version"] = 3
		saved["look"] = look
		data, err := json.Marshal(saved)
		if err != nil {
			return nil, err
		}
		temporary := lookPath + fmt.Sprintf(".%d.tmp", os.Getpid())
		if err := os.WriteFile(temporary, data, 0o600); err != nil {
			return nil, err
		}
		if err := os.Rename(temporary, lookPath); err != nil {
			_ = os.Remove(temporary)
			return nil, err
		}
		return map[string]any{"look": look}, nil
	}}, nil
}
