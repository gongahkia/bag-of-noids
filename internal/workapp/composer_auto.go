package workapp

import (
	"errors"
	"maps"
	"strings"

	appconfig "github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

type ComposerAuto struct {
	On     bool        `json:"on"`
	Levels []AutoLevel `json:"levels"`
}

// AutoLevel is one level's model now, and the one it uses unless the person chooses.
type AutoLevel struct {
	Level       string             `json:"level"`
	Use         appconfig.Defaults `json:"use"`
	Recommended appconfig.Defaults `json:"recommended"`
}

// Makers name their light and heavy models this way. A name that is not here
// only means Auto recommends the chat model itself.
var autoFamilies = map[string][]string{
	"low":  {"haiku", "luna", "nano", "mini", "flash-lite", "flash", "small"},
	"high": {"opus", "sol", "ultra", "pro", "large"},
}

// AutoLevels gives each level a ready model. Recommendations stay with the chat
// model's own provider, so Auto never sends a chat somewhere new by itself.
func AutoLevels(saved appconfig.AutoModel, models []ComposerModel, chat appconfig.Defaults) []AutoLevel {
	ready := func(item ComposerModel) bool { return item.Unavailable == "" && item.Review == "" }
	levels := make([]AutoLevel, 0, len(appconfig.AutoLevels))
	for _, level := range appconfig.AutoLevels {
		value := AutoLevel{Level: level, Recommended: chat}
		for _, family := range autoFamilies[level] {
			if hasFamily(chat.Model, family) {
				break // the chat model is already this light or heavy
			}
			if found := firstOf(models, func(item ComposerModel) bool {
				return ready(item) && item.Provider == chat.Provider && sameAgent(item, chat) && hasFamily(item.Model, family)
			}); found != nil {
				value.Recommended = appconfig.Defaults{Provider: found.Provider, Model: found.Model}
				break
			}
		}
		value.Use = value.Recommended
		if own, ok := saved.Models[level]; ok && firstOf(models, func(item ComposerModel) bool {
			return ready(item) && item.Provider == own.Provider && item.Model == own.Model
		}) != nil {
			value.Use = own
		}
		levels = append(levels, value)
	}
	return levels
}

// Models of one coding agent share a provider with every other agent's; the
// part before the slash says whose they are.
func sameAgent(item ComposerModel, chat appconfig.Defaults) bool {
	a, _, slashed := strings.Cut(item.Model, "/")
	b, _, _ := strings.Cut(chat.Model, "/")
	return !slashed || a == b
}

func hasFamily(name, family string) bool {
	name = strings.ToLower(name)
	for rest := name; ; {
		at := strings.Index(rest, family)
		if at < 0 {
			return false
		}
		end := at + len(family)
		if (at == 0 || !letter(rest[at-1])) && (end == len(rest) || !letter(rest[end])) {
			return true
		}
		rest = rest[end:]
	}
}

func letter(b byte) bool { return b >= 'a' && b <= 'z' }

func firstOf(models []ComposerModel, test func(ComposerModel) bool) *ComposerModel {
	for i := range models {
		if test(models[i]) {
			return &models[i]
		}
	}
	return nil
}

// ApplyAuto gives a message the model and budget Auto chose for it. Execution
// checks call it too, so both sides see the same options.
func ApplyAuto(options *RunOptions, decision workrun.ConversationDecision) error {
	if decision.AutoModel == "" {
		return nil
	}
	budget, err := worksession.WorkEffortBudget(decision.Level)
	if err != nil {
		return err
	}
	options.ModelProvider, options.ModelName = decision.AutoProvider, decision.AutoModel
	options.MaxSteps, options.Code.MaxSteps = budget.MaxSteps, budget.CodeMaxSteps
	return nil
}

func (m Model) composerAuto() *ComposerAuto {
	if m.config.SaveAutoModel == nil || m.modelStatus.Provider == "" {
		return nil
	}
	return &ComposerAuto{On: m.desktop.AutoModel.On, Levels: AutoLevels(m.desktop.AutoModel, m.composerModels, appconfig.Defaults{Provider: m.modelStatus.Provider, Model: m.modelStatus.Model})}
}

// setAuto turns Auto on, or chooses one level's model and leaves it on or off.
func (m *Model) setAuto(action ComposerAction) error {
	if m.config.SaveAutoModel == nil {
		return errors.New("Auto is unavailable.")
	}
	next := appconfig.AutoModel{On: true, Models: maps.Clone(m.desktop.AutoModel.Models)}
	if action.Effort != "" {
		next.On = m.desktop.AutoModel.On
		chosen, found := appconfig.Defaults{Provider: action.Provider, Model: action.Model}, false
		for _, item := range m.composerModels {
			found = found || item.Provider == chosen.Provider && item.Model == chosen.Model && item.Unavailable == "" && item.Review == ""
		}
		if !found {
			return errors.New("This model is no longer available. Open Manage models to configure it.")
		}
		if next.Models == nil {
			next.Models = map[string]appconfig.Defaults{}
		}
		next.Models[action.Effort] = chosen
		for _, level := range m.composerAuto().Levels { // the recommended model is not pinned, so it can improve later
			if level.Level == action.Effort && level.Recommended == chosen {
				delete(next.Models, action.Effort)
			}
		}
	}
	return m.saveAuto(next)
}

func (m *Model) stopAuto() error {
	if !m.desktop.AutoModel.On {
		return nil
	}
	return m.saveAuto(appconfig.AutoModel{Models: m.desktop.AutoModel.Models})
}

func (m *Model) saveAuto(next appconfig.AutoModel) error {
	if err := next.Validate(); err != nil {
		return err
	}
	if err := m.config.SaveAutoModel(next); err != nil {
		return err
	}
	m.desktop.AutoModel = next
	m.preferencesRevision++
	return nil
}

// autoUses says whether Auto may have given a saved request its model, so a
// retry with that model is not a change of model.
func (m Model) autoUses(options RunOptions) bool {
	if !m.desktop.AutoModel.On || m.composerAuto() == nil {
		return false
	}
	for _, level := range m.composerAuto().Levels {
		if level.Use.Provider == options.ModelProvider && level.Use.Model == options.ModelName {
			return true
		}
	}
	return false
}
