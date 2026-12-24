package config

import (
	"errors"
	"slices"
	"strings"
)

// AutoLevels are the levels Auto chooses between, lightest first.
var AutoLevels = []string{"low", "standard", "high"}

// AutoModel lets the chat model pick the level of each message. Models holds
// only the levels the person chose a model for; the rest use the recommended one.
type AutoModel struct {
	On     bool                `json:"on,omitempty"`
	Models map[string]Defaults `json:"models,omitempty"`
}

func (a AutoModel) Validate() error {
	for level, chosen := range a.Models {
		if !slices.Contains(AutoLevels, level) || strings.TrimSpace(chosen.Provider) == "" || strings.TrimSpace(chosen.Model) == "" || len(chosen.Provider) > 128 || len(chosen.Model) > 512 || strings.ContainsAny(chosen.Provider+chosen.Model, "\x00\r\n") {
			return errors.New("invalid model for Auto")
		}
	}
	return nil
}
