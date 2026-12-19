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

	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

// The person's bread (the avatar above the chat). The web app keeps its look
// in avatar.json and names the file in HOT_CROSS_BUNS_BREAD_FILE; beside it,
// bread-options.json lists every kind, colour, texture and extra the bread
// can be drawn with (written from web/public/bread-look.mjs at start). The
// model reads both through the bread topic, decides what fits the request
// and saves a look here; the web app sees the file change and redraws it.

type breadOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type breadOptions struct {
	Kinds      []breadOption            `json:"kinds"`
	Textures   []breadOption            `json:"textures"`
	Colors     []breadOption            `json:"colors"`
	Extras     map[string][]breadOption `json:"extras"`
	Limbs      []breadOption            `json:"limbs"`
	Default    map[string]string        `json:"default"`
	NameLength int                      `json:"name_length"`
}

var breadHex = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func breadFiles() (look, options string, err error) {
	look = strings.TrimSpace(os.Getenv("HOT_CROSS_BUNS_BREAD_FILE"))
	if look == "" || !filepath.IsAbs(look) {
		return "", "", errors.New("the bread can only be changed from the Hot Cross Buns app")
	}
	return look, filepath.Join(filepath.Dir(look), "bread-options.json"), nil
}

func readBreadOptions(path string) (breadOptions, error) {
	var options breadOptions
	data, err := os.ReadFile(path)
	if err != nil {
		return options, errors.New("the bread's options are not available yet; reload Hot Cross Buns and try again")
	}
	if err := json.Unmarshal(data, &options); err != nil || len(options.Kinds) == 0 || options.Default == nil {
		return options, errors.New("the bread's options could not be read")
	}
	return options, nil
}

// The saved file, kept whole so the icon record the web app writes survives.
func readBreadFile(path string, options breadOptions) (map[string]any, map[string]string, error) {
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

func breadIDs(list []breadOption) []string {
	ids := make([]string, len(list))
	for i, option := range list {
		ids[i] = option.ID
	}
	return ids
}

func (c hotCrossBunsAppController) inspectBread() (any, error) {
	lookPath, optionsPath, err := breadFiles()
	if err != nil {
		return nil, err
	}
	options, err := readBreadOptions(optionsPath)
	if err != nil {
		return nil, err
	}
	_, look, err := readBreadFile(lookPath, options)
	if err != nil {
		return nil, err
	}
	return map[string]any{"current": look, "options": options,
		"note": "Colours may be any #rrggbb as well as the named ones. Each extra slot holds one item; none removes it."}, nil
}

func (c hotCrossBunsAppController) prepareBread(change workrun.AppChange) (workrun.AppMutation, error) {
	lookPath, optionsPath, err := breadFiles()
	if err != nil {
		return workrun.AppMutation{}, err
	}
	options, err := readBreadOptions(optionsPath)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	var patch map[string]string
	if err := workrun.DecodeAppArguments(change.Value, &patch); err != nil {
		return workrun.AppMutation{}, errors.New("give the bread's fields as text, for example {\"kind\":\"croissant\",\"hat\":\"beret\"}")
	}
	if len(patch) == 0 {
		return workrun.AppMutation{}, errors.New("choose at least one thing to change about the bread")
	}
	allowed := map[string][]string{"kind": breadIDs(options.Kinds), "texture": breadIDs(options.Textures)}
	for slot, list := range options.Extras {
		allowed[slot] = breadIDs(list)
	}
	clean := map[string]string{}
	for key, value := range patch {
		value = strings.TrimSpace(value)
		switch {
		case key == "name":
			value = strings.Join(strings.Fields(value), " ")
			if value == "" || strings.ContainsAny(value, "<>") || utf8.RuneCountInString(value) > max(options.NameLength, 1) {
				return workrun.AppMutation{}, fmt.Errorf("the bread's name must be plain text of at most %d characters", options.NameLength)
			}
		case key == "color" || key == "limbs":
			value = strings.ToLower(value)
			if !breadHex.MatchString(value) {
				return workrun.AppMutation{}, fmt.Errorf("%s must be a colour like #e39a48", key)
			}
		default:
			ids, ok := allowed[key]
			if !ok {
				return workrun.AppMutation{}, fmt.Errorf("the bread has no %q; inspect topic bread for its fields", key)
			}
			if !slices.Contains(ids, value) {
				return workrun.AppMutation{}, fmt.Errorf("%s %q is not available; choose one of %s", key, value, strings.Join(ids, ", "))
			}
		}
		clean[key] = value
	}
	_, before, err := readBreadFile(lookPath, options)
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
	summary := "The bread already looks like that."
	if len(changed) > 0 {
		summary = "Bread changed (" + strings.Join(changed, ", ") + ")."
	}
	return workrun.AppMutation{Summary: summary, Preview: map[string]any{"before": before, "change": clean}, Apply: func(ctx context.Context) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		saved, look, err := readBreadFile(lookPath, options)
		if err != nil {
			return nil, err
		}
		for key, value := range clean {
			look[key] = value
		}
		saved["version"] = 2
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
