package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/cliagent"
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
)

// acpBrain runs installed agent CLIs that speak the Agent Client Protocol
// (Gemini CLI, OpenCode, Qwen Code, Copilot CLI, Kimi, Mistral Vibe, Goose)
// through Noids' tool loop. Model names are "<agent>" for the agent's own
// default model, or "<agent>/<agent model>".
const acpBrain = cliagent.ACPModelProvider

// acpAgentsOff lets tests and users turn the route off.
func acpAgentsOff() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("BAG_OF_NOIDS_ACP")), "off")
}

func acpInstalled() []cliagent.ACPAgent {
	if acpAgentsOff() {
		return nil
	}
	var installed []cliagent.ACPAgent
	for _, a := range cliagent.ACPAgents {
		if a.Installed() {
			installed = append(installed, a)
		}
	}
	return installed
}

// The model list of each agent is cached on disk, so short-lived helper
// processes can read what the long-lived backend fetched in the background.
// Opening the model picker never waits on an agent.
type acpModelCacheFile struct {
	Version int                         `json:"version"`
	Agents  map[string]acpModelCacheRow `json:"agents"`
}

type acpModelCacheRow struct {
	Models  []string  `json:"models"`
	Checked time.Time `json:"checked"`
	// Failed records that the last check could not open a session, usually
	// because the agent is not signed in. Rows saved before this field read
	// as successful.
	Failed bool `json:"failed,omitempty"`
}

var acpModelCacheMu sync.Mutex
var acpRefreshing sync.Map

func acpModelCachePath(stateDir string) string {
	return filepath.Join(stateDir, names.Data(stateDir), "acp-models.json")
}

func readACPModelCache(stateDir string) acpModelCacheFile {
	value := acpModelCacheFile{Version: 1, Agents: map[string]acpModelCacheRow{}}
	if data, err := os.ReadFile(acpModelCachePath(stateDir)); err == nil {
		var saved acpModelCacheFile
		if json.Unmarshal(data, &saved) == nil && saved.Version == 1 && saved.Agents != nil {
			value = saved
		}
	}
	return value
}

func writeACPModels(stateDir, agentID string, models []string, now time.Time) {
	writeACPModelRow(stateDir, agentID, acpModelCacheRow{Models: models, Checked: now.UTC()})
}

// writeACPProbeFailure keeps the agent out of the model picker until a later
// check opens a session.
func writeACPProbeFailure(stateDir, agentID string, now time.Time) {
	writeACPModelRow(stateDir, agentID, acpModelCacheRow{Checked: now.UTC(), Failed: true})
}

func writeACPModelRow(stateDir, agentID string, row acpModelCacheRow) {
	acpModelCacheMu.Lock()
	defer acpModelCacheMu.Unlock()
	value := readACPModelCache(stateDir)
	value.Agents[agentID] = row
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	path := acpModelCachePath(stateDir)
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	temporary := path + ".tmp"
	if os.WriteFile(temporary, data, 0o600) == nil {
		_ = os.Rename(temporary, path)
	}
}

func acpCatalog(stateDir string, a cliagent.ACPAgent) []string {
	models, _ := acpReady(stateDir, a)
	return models
}

// acpReady reports whether the agent has opened a session in its latest
// check, which is the closest local sign that it is signed in and usable, and
// the models it offered. An agent never checked, or whose check failed, is not
// ready; checking starts in the background and never blocks the caller.
func acpReady(stateDir string, a cliagent.ACPAgent) ([]string, bool) {
	if stateDir == "" {
		return nil, false
	}
	acpModelCacheMu.Lock()
	row := readACPModelCache(stateDir).Agents[a.ID]
	acpModelCacheMu.Unlock()
	if time.Since(row.Checked) > 10*time.Minute {
		if _, running := acpRefreshing.LoadOrStore(a.ID, true); !running {
			go func() {
				defer acpRefreshing.Delete(a.ID)
				ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
				defer cancel()
				models, err := cliagent.ACPModels(ctx, a)
				if err == nil {
					writeACPModels(stateDir, a.ID, models, time.Now())
				} else if ctx.Err() == nil {
					writeACPProbeFailure(stateDir, a.ID, time.Now())
				}
			}()
		}
	}
	if row.Checked.IsZero() || row.Failed {
		return nil, false
	}
	return row.Models, true
}

// acpLabel is the picker label: "OpenCode" for the agent's default model,
// "OpenCode · big-pickle" for one of its models.
func acpLabel(name string) string {
	a, model, found := cliagent.FindACPAgentByModel(name)
	if !found {
		return name
	}
	if model == "" {
		return a.Name
	}
	if _, rest, ok := strings.Cut(model, "/"); ok && strings.HasPrefix(model, a.ID+"/") {
		model = rest
	}
	return a.Name + " · " + model
}

func acpDefaultModel(config.Settings) string {
	if installed := acpInstalled(); len(installed) > 0 {
		return installed[0].ID
	}
	return ""
}

func acpParse(name string) (cliagent.ACPAgent, string, error) {
	id, model, _ := strings.Cut(strings.TrimSpace(name), "/")
	a, found := cliagent.FindACPAgent(id)
	if !found {
		return cliagent.ACPAgent{}, "", errors.New("choose an ACP agent such as gemini, opencode or qwen")
	}
	if len(model) > 128 || strings.ContainsAny(model, " \t\r\n") {
		return cliagent.ACPAgent{}, "", errors.New("the agent model name is invalid")
	}
	return a, model, nil
}

func acpIssue(settings config.Settings, name string) error {
	if acpAgentsOff() {
		return errors.New("ACP agents are turned off (BAG_OF_NOIDS_ACP=off)")
	}
	a, _, err := acpParse(name)
	if err != nil {
		return err
	}
	if !a.Installed() {
		return errors.New("install " + a.Name + " and put " + a.Command + " on Bag of Noids' PATH")
	}
	return nil
}

func acpProcessing(name string) workapp.ModelProcessing {
	a, _, _ := acpParse(name)
	description := "The installed " + a.Name + " sends selected context to its model provider under the login you gave it. "
	switch a.Reasoning {
	case "hidden":
		description += "Reasoning hidden: it did not share its reasoning in testing, so the activity view shows only its answers and tool use."
	case "model":
		description += "Its reasoning appears in the activity view when the chosen model reasons; some models share none."
	default:
		description += "Reasoning not yet checked: the activity view shows any thoughts it shares."
	}
	return workapp.ModelProcessing{Kind: "remote", Destination: a.Name, Description: description}
}

func acpContextPolicy(name string) agent.ContextPolicy {
	// The agent manages its own context window; Noids only bounds what it sends.
	return agent.ContextPolicy{Provider: acpBrain, Model: name, Window: 128000, Encoding: "o200k_base", Source: "ACP agent manages its own context"}.Normalized()
}

func acpModel(settings config.Settings, name string) (agent.Model, error) {
	if err := acpIssue(settings, name); err != nil {
		return nil, err
	}
	a, model, _ := acpParse(name)
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return cliagent.ACPModel{Agent: a, Model: model, Relay: []string{executable, "acp-mcp-relay"}}, nil
}
