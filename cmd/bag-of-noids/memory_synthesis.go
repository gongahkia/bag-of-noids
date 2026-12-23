package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/memory"
	"github.com/gongahkia/bag-of-noids/internal/memorysynthesis"
	"github.com/gongahkia/bag-of-noids/internal/state"
	sharedusage "github.com/gongahkia/bag-of-noids/internal/usage"
)

func synthesisIdentity(settings config.Settings) string {
	data, _ := json.Marshal(struct {
		Mode              string
		InferenceMode     string
		History, Learning bool
		Defaults          config.Defaults
		Windows           map[string]int
		Endpoints         map[string]string
		Options           map[string]map[string]string
		Custom            []config.CustomProvider
	}{settings.Desktop.SynthesisMode(), settings.InferenceMode, settings.Desktop.RefersToChats(), settings.Desktop.LearnsFromChats(), settings.Defaults, settings.ContextWindows, settings.ProviderEndpoints, settings.ProviderOptions, settings.CustomProviders})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func runDueMemorySynthesis(ctx context.Context, stateDir string, now time.Time) error {
	settings, e := loadSettings()
	if e != nil {
		return e
	}
	if settings.Desktop.SynthesisMode() == "off" {
		return nil
	}
	release, e := state.Guard(stateDir, false)
	if e != nil {
		return e
	}
	defer release()
	store, e := memorysynthesis.Open(stateDir)
	if e != nil {
		return e
	}
	identity := synthesisIdentity(settings)
	bounded, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	check := func(ctx context.Context) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		current, e := loadSettings()
		if e != nil {
			return e
		}
		if synthesisIdentity(current) != identity {
			return errors.New("memory synthesis settings or privacy changed")
		}
		return nil
	}
	// A settings change interrupts inference, and publication rechecks it again.
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-bounded.Done():
				return
			case <-ticker.C:
				if check(bounded) != nil {
					cancel()
					return
				}
			}
		}
	}()
	modelContext := sharedusage.WithState(sharedusage.WithCategory(bounded, "memory_synthesis"), stateDir)
	_, e = store.Run(modelContext, memorysynthesis.Options{Mode: settings.Desktop.SynthesisMode(), IncludeHistory: settings.Desktop.RefersToChats() && settings.Desktop.LearnsFromChats(), Now: now, Check: check, Model: func() (agent.Model, error) {
		if settings.Defaults.Provider == "" || settings.Defaults.Model == "" {
			return nil, errors.New("select a chat model before memory synthesis can run")
		}
		return nativeWorkModel(settings.Defaults.Provider, settings.Defaults.Model, "")
	}})
	return e
}
func memorySynthesisLoop(ctx context.Context, stateDir string) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			_ = runDueMemorySynthesis(ctx, stateDir, now)
			_, _ = runDueMemoryUpkeep(stateDir, now)
		}
	}
}

// memoryUpkeepInterval spaces lossless memory compaction (duplicates and
// long-expired entries move to a restorable archive) to once a day.
const memoryUpkeepInterval = 24 * time.Hour

type memoryUpkeepStatus struct {
	Version int                 `json:"version"`
	LastRun time.Time           `json:"last_run"`
	Report  memory.UpkeepReport `json:"report"`
}

func memoryUpkeepStatusPath(stateDir string) string {
	return filepath.Join(stateDir, names.Data(stateDir), "memory-upkeep.json")
}

// runDueMemoryUpkeep runs at most once per interval and records what it moved.
func runDueMemoryUpkeep(stateDir string, now time.Time) (bool, error) {
	path := memoryUpkeepStatusPath(stateDir)
	var status memoryUpkeepStatus
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &status) == nil && now.Sub(status.LastRun) < memoryUpkeepInterval && !status.LastRun.After(now) {
		return false, nil
	}
	release, err := state.Guard(stateDir, false)
	if err != nil {
		return false, err
	}
	defer release()
	store, err := memory.Open(stateDir)
	if err != nil {
		return false, err
	}
	report, err := store.Upkeep()
	status = memoryUpkeepStatus{Version: 1, LastRun: now.UTC(), Report: report}
	data, marshalErr := json.Marshal(status)
	if marshalErr == nil {
		_ = writePrivateFile(path, data)
	}
	return true, err
}

func memoryUpkeepDetail(stateDir string) string {
	detail := "Once a day, exact duplicate memories and memories expired for over 30 days move to a restorable archive. Nothing is deleted, and topics stay remembered."
	var status memoryUpkeepStatus
	if data, err := os.ReadFile(memoryUpkeepStatusPath(stateDir)); err == nil && json.Unmarshal(data, &status) == nil && !status.LastRun.IsZero() {
		detail += fmt.Sprintf(" Last run %s: %d duplicates and %d expired archived.", status.LastRun.Local().Format("2 Jan 15:04"), len(status.Report.Duplicates), len(status.Report.Expired))
	}
	if store, err := memory.Open(stateDir); err == nil {
		if archived, err := store.ArchivedMemories(); err == nil && len(archived) > 0 {
			detail += fmt.Sprintf(" %d memories are in the archive.", len(archived))
		}
	}
	return detail + ` To see or restore archived memories, ask in chat, for example "show my archived memories".`
}
