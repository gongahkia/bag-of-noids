package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

// The person's own noid, the character over the chat. The web app keeps it in
// avatar.json and names the file in BAG_OF_NOIDS_LOOK_FILE; beside it,
// look-options.json holds the shapes and colours noids are drawn with (written
// from web/public at start). Its name and what it is can be changed; the web app
// sees the file change and has it drawn again (work_noid_line.go).

type lookOptions struct {
	Lines        []lookLine  `json:"lines"`
	Colors       []lookColor `json:"colors"`
	MostPoints   int         `json:"most_points"`
	PointsLength int         `json:"points_length"`
	ReasonLength int         `json:"reason_length"`
	NameLength   int         `json:"name_length"`
	AboutLength  int         `json:"about_length"`
}

type lookColor struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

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
	if err := json.Unmarshal(data, &options); err != nil || len(options.Lines) == 0 || len(options.Colors) == 0 {
		return options, errors.New("the look's options could not be read")
	}
	return options, nil
}

// The saved file, kept whole so the icon record the web app writes survives.
func readLookFile(path string) (saved, look map[string]any, err error) {
	saved = map[string]any{}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	if err == nil && json.Unmarshal(data, &saved) != nil {
		saved = map[string]any{}
	}
	look, _ = saved["look"].(map[string]any)
	if look == nil {
		look = map[string]any{}
	}
	if name, _ := look["name"].(string); name == "" {
		look["name"] = "Bag of Noids"
	}
	return saved, look, nil
}

func (c appController) inspectLook() (any, error) {
	path, _, err := lookFiles()
	if err != nil {
		return nil, err
	}
	_, look, err := readLookFile(path)
	if err != nil {
		return nil, err
	}
	return map[string]any{"name": look["name"], "about": look["about"], "drawn_as": look["reason"], "note": ownLook}, nil
}

func (c appController) prepareLook(change workrun.AppChange) (workrun.AppMutation, error) {
	path, optionsPath, err := lookFiles()
	if err != nil {
		return workrun.AppMutation{}, err
	}
	options, err := readLookOptions(optionsPath)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	var patch map[string]json.RawMessage
	if err := workrun.DecodeAppArguments(change.Value, &patch); err != nil {
		return workrun.AppMutation{}, err
	}
	words := map[string]string{}
	for key, raw := range patch {
		most := map[string]int{"name": options.NameLength, "about": options.AboutLength}[key]
		if most == 0 {
			return workrun.AppMutation{}, errors.New(ownLook)
		}
		var text string
		if json.Unmarshal(raw, &text) != nil {
			return workrun.AppMutation{}, fmt.Errorf("the %s must be text", key)
		}
		text = strings.Join(strings.Fields(text), " ")
		if key == "name" && text == "" || strings.ContainsAny(text, "<>") || utf8.RuneCountInString(text) > most {
			return workrun.AppMutation{}, fmt.Errorf("the %s must be plain text of at most %d characters", key, most)
		}
		words[key] = text
	}
	if len(words) == 0 {
		return workrun.AppMutation{}, errors.New("give the new name, or about: what the noid is")
	}
	_, before, err := readLookFile(path)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	summary := []string{}
	if name, ok := words["name"]; ok {
		summary = append(summary, "The noid is now called "+name+".")
	}
	if about, ok := words["about"]; ok && about != "" {
		summary = append(summary, "The noid is turning into: "+about+".")
	} else if ok {
		summary = append(summary, "The noid is turning into what its name suggests.")
	}
	return workrun.AppMutation{Summary: strings.Join(summary, " "), Preview: map[string]any{"before": map[string]any{"name": before["name"], "about": before["about"]}, "after": words}, Apply: func(ctx context.Context) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		saved, look, err := readLookFile(path)
		if err != nil {
			return nil, err
		}
		for key, text := range words {
			look[key] = text
		}
		saved["version"], saved["look"] = 3, look
		data, err := json.Marshal(saved)
		if err != nil {
			return nil, err
		}
		temporary := path + fmt.Sprintf(".%d.tmp", os.Getpid())
		if err := os.WriteFile(temporary, data, 0o600); err != nil {
			return nil, err
		}
		if err := os.Rename(temporary, path); err != nil {
			_ = os.Remove(temporary)
			return nil, err
		}
		return map[string]any{"name": look["name"], "about": look["about"], "note": "The app redraws it within about a minute."}, nil
	}}, nil
}
