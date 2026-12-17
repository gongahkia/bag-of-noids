package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/cliagent"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/workapp"
)

// piBrain serves every model the user's installed Pi is signed in to
// (subscriptions, API keys and local servers) through HCB's tool loop.
// Model names are "<pi provider>/<pi model>".
const piBrain = cliagent.PiModelProvider

// findPi locates the installed Pi. HOT_CROSS_BUNS_PI=off turns the route off.
var findPi = func() (cliagent.PiInstall, error) {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("HOT_CROSS_BUNS_PI")), "off") {
		return cliagent.PiInstall{}, errors.New("the Pi route is turned off (HOT_CROSS_BUNS_PI=off)")
	}
	return cliagent.FindPi()
}

var newPiBridge = func(install cliagent.PiInstall) *cliagent.PiBridge {
	return &cliagent.PiBridge{Install: install}
}

var piState struct {
	sync.Mutex
	bridge  *cliagent.PiBridge
	index   string
	models  []cliagent.PiCatalogModel
	checked time.Time
	ok      bool
}

// sharedPiBridge returns the process-wide bridge for the installed Pi,
// replacing it when the installation changes.
func sharedPiBridge() (*cliagent.PiBridge, error) {
	install, err := findPi()
	if err != nil {
		return nil, err
	}
	piState.Lock()
	defer piState.Unlock()
	if piState.bridge == nil || piState.index != install.Index {
		if piState.bridge != nil {
			piState.bridge.Close()
		}
		piState.bridge, piState.index, piState.checked = newPiBridge(install), install.Index, time.Time{}
	}
	return piState.bridge, nil
}

// piCatalog lists the models Pi can use with the user's current logins,
// cached for ten minutes (one after a failure). Listing reads Pi's local
// catalogue and credential state; it makes no model request.
func piCatalog() []cliagent.PiCatalogModel {
	bridge, err := sharedPiBridge()
	if err != nil {
		return nil
	}
	piState.Lock()
	ttl := time.Minute
	if piState.ok {
		ttl = 10 * time.Minute
	}
	if !piState.checked.IsZero() && time.Since(piState.checked) < ttl {
		models := piState.models
		piState.Unlock()
		return models
	}
	piState.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	models, err := bridge.Models(ctx)
	piState.Lock()
	defer piState.Unlock()
	piState.checked, piState.ok = time.Now(), err == nil
	if err == nil {
		piState.models = models
	}
	return piState.models
}

func piCatalogModel(name string) (cliagent.PiCatalogModel, bool) {
	for _, model := range piCatalog() {
		if model.HCBName() == name {
			return model, true
		}
	}
	return cliagent.PiCatalogModel{}, false
}

func piDefaultModel(settings config.Settings) string {
	if models := piCatalog(); len(models) > 0 {
		return models[0].HCBName()
	}
	return ""
}

func piIssue(settings config.Settings, name string) error {
	if _, err := findPi(); err != nil {
		return err
	}
	if !cliagent.ValidPiModelName(name) {
		return errors.New("choose a Pi model as provider/model")
	}
	if _, found := piCatalogModel(name); !found {
		return errors.New("Pi has no login for this model; sign in with pi /login or choose another model")
	}
	return nil
}

func piProcessing(name string) workapp.ModelProcessing {
	model, _ := piCatalogModel(name)
	provider, _, _ := strings.Cut(name, "/")
	if model.Local {
		return workapp.ModelProcessing{Kind: "local_endpoint", Description: "Pi sends selected context to the local model server it is configured for."}
	}
	return workapp.ModelProcessing{Kind: "remote", Destination: provider, Description: "The installed Pi sends selected context to " + provider + " under the login or key you gave Pi. Subscription logins use your plan allowance."}
}

func piContextPolicy(name string) agent.ContextPolicy {
	model, _ := piCatalogModel(name)
	policy := agent.ContextPolicy{Provider: piBrain, Model: name, Window: 32768, Source: "unknown deployment fallback"}
	if model.ContextWindow >= 1024 {
		policy = agent.ContextPolicy{Provider: piBrain, Model: name, Window: model.ContextWindow, Encoding: "o200k_base", Source: "Pi reported model limit"}
		policy.OutputReserve = min(32768, policy.Window/8)
		if model.MaxTokens > 0 {
			policy.OutputReserve = min(policy.OutputReserve, model.MaxTokens)
		}
	}
	return policy.Normalized()
}

// piModel builds the Pi route for one model. Hosted models also pass HCB's
// cloud-inference check on every request.
func piModel(settings config.Settings, name string) (agent.Model, error) {
	if err := piIssue(settings, name); err != nil {
		return nil, err
	}
	bridge, err := sharedPiBridge()
	if err != nil {
		return nil, err
	}
	model := cliagent.PiModel{Bridge: bridge, Name: name}
	if entry, _ := piCatalogModel(name); entry.Local {
		return model, nil
	}
	return model, nil
}
