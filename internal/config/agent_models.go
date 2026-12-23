package config

import (
	"errors"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/cliagent"
)

// MaxAgentModels bounds each of the approved and rejected agent model lists.
const MaxAgentModels = 256

// IsAgentModelProvider reports whether provider names a route whose models
// Noids finds on this computer (Pi logins and installed ACP agents). Those
// models reach the model picker only once the user adds them in Models.
func IsAgentModelProvider(provider string) bool {
	return provider == cliagent.PiModelProvider || provider == cliagent.ACPModelProvider
}

// HasAgentModel reports whether the user added this agent model.
func (s Settings) HasAgentModel(provider, name string) bool {
	for _, choice := range s.AgentModels {
		if choice.Provider == provider && choice.Model == name {
			return true
		}
	}
	return false
}

// RejectedAgentModel reports whether the user declined this agent model.
func (s Settings) RejectedAgentModel(provider, name string) bool {
	for _, choice := range s.RejectedAgentModels {
		if choice.Provider == provider && choice.Model == name {
			return true
		}
	}
	return false
}

// AddAgentModel approves an agent model the user chose, so choosing one also
// approves it, and clears any earlier rejection. Other providers are ignored.
func (s *Settings) AddAgentModel(provider, name string) {
	name = strings.TrimSpace(name)
	if !IsAgentModelProvider(provider) || name == "" {
		return
	}
	kept := s.RejectedAgentModels[:0]
	for _, choice := range s.RejectedAgentModels {
		if choice.Provider != provider || choice.Model != name {
			kept = append(kept, choice)
		}
	}
	s.RejectedAgentModels = kept
	if len(s.RejectedAgentModels) == 0 {
		s.RejectedAgentModels = nil
	}
	if s.HasAgentModel(provider, name) || len(s.AgentModels) >= MaxAgentModels {
		return
	}
	s.AgentModels = append(s.AgentModels, ModelChoice{Provider: provider, Model: name})
}

func validateAgentModels(approved, rejected []ModelChoice) error {
	for _, choice := range approved {
		for _, other := range rejected {
			if choice == other {
				return errors.New("an agent model is both approved and rejected")
			}
		}
	}
	if err := validateAgentModelList(approved); err != nil {
		return err
	}
	return validateAgentModelList(rejected)
}

func validateAgentModelList(choices []ModelChoice) error {
	if len(choices) > MaxAgentModels {
		return errors.New("configuration has too many added agent models")
	}
	seen := map[ModelChoice]bool{}
	for _, choice := range choices {
		if !IsAgentModelProvider(choice.Provider) || choice.Model == "" || strings.TrimSpace(choice.Model) != choice.Model || len(choice.Model) > 512 || strings.ContainsAny(choice.Model, "\x00\r\n") || seen[choice] {
			return errors.New("saved agent model is invalid or duplicated")
		}
		seen[choice] = true
	}
	return nil
}
