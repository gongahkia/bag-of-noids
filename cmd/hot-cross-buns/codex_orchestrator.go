package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/cliagent"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/model"
)

const codexOrchestrator = cliagent.CodexModelProvider

// codexOrchestratorModel is the Codex model HCB uses when none is selected:
// HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_MODEL when set, otherwise the default the
// signed-in CLI last reported, otherwise the CLI's known default.
func codexOrchestratorModel() string {
	if name := strings.TrimSpace(os.Getenv("HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_MODEL")); name != "" {
		return name
	}
	for _, item := range codexCatalogCached() {
		if item.Default {
			return item.ID
		}
	}
	return model.CodexCLIModels()[0]
}

// codexChoices lists Codex models for the picker without starting Codex: the
// known models, then any others the CLI last reported.
func codexChoices() []string {
	choices := model.CodexCLIModels()
	for _, item := range codexCatalogCached() {
		if !slices.Contains(choices, item.ID) {
			choices = append(choices, item.ID)
		}
	}
	return choices
}

// codexEngine locates the installed Codex CLI and its login without starting it.
func codexEngine(name string) (cliagent.CodexModel, error) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return cliagent.CodexModel{}, errors.New("the Codex orchestrator requires macOS or Linux CLI isolation")
	}
	path, err := exec.LookPath("codex")
	if err != nil {
		return cliagent.CodexModel{}, errors.New("install Codex CLI and put it on Hot Cross Buns's PATH")
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return cliagent.CodexModel{}, errors.New("the installed Codex CLI could not be located")
	}
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return cliagent.CodexModel{}, errors.New("the local Codex home could not be located")
		}
		home = filepath.Join(userHome, ".codex")
	}
	effort := os.Getenv("HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_EFFORT")
	switch effort {
	case "", "low", "medium", "high", "xhigh", "max", "ultra":
	default:
		return cliagent.CodexModel{}, errors.New("invalid Codex orchestrator reasoning effort")
	}
	return cliagent.CodexModel{Effort: effort, Config: cliagent.Config{
		Kind: "codex", AuthMode: "codex_login", CodexHome: home, Executable: path,
		Model: name, TimeoutSeconds: codexTurnTimeoutSeconds,
	}}, nil
}

// codexTurnTimeoutSeconds bounds one Codex CLI turn. The same engine serves
// as a Work worker, where a reasoning model writing a whole file or tool in
// one turn routinely needs several minutes; 150 seconds failed such runs.
// The user can still stop a run at any time, and run budgets still apply.
const codexTurnTimeoutSeconds = 600

func configuredCodexOrchestrator(name string) (cliagent.CodexModel, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return cliagent.CodexModel{}, errors.New("choose a Codex model; sign in with codex login if none are listed")
	}
	return codexEngine(name)
}

// codexAvailable reports whether the Codex CLI is installed and signed in
// with ChatGPT. It only checks the binary and the login file.
func codexAvailable() bool {
	engine, err := codexEngine("")
	return err == nil && engine.CheckLogin() == nil
}

var codexCatalog struct {
	sync.Mutex
	models  []cliagent.CodexCatalogModel
	checked time.Time
	ok      bool
	loading chan struct{}
}

// codexCatalogCached returns the models the signed-in Codex CLI last
// reported. It never starts Codex.
func codexCatalogCached() []cliagent.CodexCatalogModel {
	codexCatalog.Lock()
	defer codexCatalog.Unlock()
	return codexCatalog.models
}

// refreshCodexCatalogSoon starts one background model/list when the cache is
// older than ten minutes (one after a failure). Callers use it only when
// Codex is about to run anyway, so opening the picker stays offline.
func refreshCodexCatalogSoon() {
	codexCatalog.Lock()
	defer codexCatalog.Unlock()
	ttl := time.Minute
	if codexCatalog.ok {
		ttl = 10 * time.Minute
	}
	if codexCatalog.loading != nil || !codexCatalog.checked.IsZero() && time.Since(codexCatalog.checked) < ttl {
		return
	}
	codexCatalog.loading = make(chan struct{})
	go refreshCodexCatalog(codexCatalog.loading)
}

func refreshCodexCatalog(done chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var models []cliagent.CodexCatalogModel
	engine, err := codexEngine("")
	if err == nil {
		models, err = engine.ListModels(ctx)
	}
	codexCatalog.Lock()
	codexCatalog.checked, codexCatalog.ok, codexCatalog.loading = time.Now(), err == nil, nil
	if err == nil {
		codexCatalog.models = models
	}
	codexCatalog.Unlock()
	close(done)
}

func codexOrchestratorIssue(settings config.Settings, name string) error {
	engine, err := configuredCodexOrchestrator(name)
	if err != nil {
		return err
	}
	return engine.CheckLogin()
}
