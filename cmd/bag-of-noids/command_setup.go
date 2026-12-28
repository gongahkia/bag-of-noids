package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/connector"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/state"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

// setupStatus is what the setup checklist observes. It holds no account
// data: whether connections exist, whether a real read worked, and whether
// a daily brief is scheduled.
type setupStatus struct {
	SubscriptionGoogle bool             `json:"subscription_google"`
	Google             []ConnectorCheck `json:"google,omitempty"`
	DailyBrief         bool             `json:"daily_brief"`
	Model              bool             `json:"model"`
}

// setupCommand backs the self-observing setup checklist in the web app.
//
//	bag-of-noids setup check [--google] --json
//	bag-of-noids setup use-subscription-google
//	bag-of-noids setup use-codex
//	bag-of-noids setup ask TEXT
func setupCommand(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: bag-of-noids setup check [--google] --json | setup use-subscription-google")
	}
	switch args[0] {
	case "check":
		google := false
		for _, arg := range args[1:] {
			switch arg {
			case "--google":
				google = true
			case "--json":
			default:
				return fmt.Errorf("unknown setup check option %q", arg)
			}
		}
		status, err := readSetupStatus(context.Background(), subscriptionBridge, google)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(status)
	case "ask":
		if len(args) != 2 {
			return errors.New("usage: bag-of-noids setup ask TEXT")
		}
		if err := askInMainChat(args[1]); err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(map[string]bool{"asked": true})
	case "use-codex":
		// Someone who just signed in with ChatGPT has a model to talk to. A
		// model they chose themselves is never replaced.
		store, settings, err := connectorSettings()
		if err != nil {
			return err
		}
		if settings.Defaults.Provider == "" {
			if err := (workModelDefaults{settings: store}).SetDefaults(codexOrchestrator, ""); err != nil {
				return err
			}
		}
		return json.NewEncoder(out).Encode(map[string]bool{"model": true})
	case "use-subscription-google":
		brain := "codex"
		if len(args) == 3 && args[1] == "--via" && (args[2] == "codex" || args[2] == "claude") {
			brain = args[2]
		} else if len(args) != 1 {
			return errors.New("usage: bag-of-noids setup use-subscription-google [--via codex|claude]")
		}
		if err := addSubscriptionGoogle(brain); err != nil {
			return err
		}
		status, err := readSetupStatus(context.Background(), subscriptionBridge, true)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(status)
	}
	return fmt.Errorf("unknown setup action %q", args[0])
}

// askInMainChat adds a message from the noid to the main chat, without a model.
func askInMainChat(text string) error {
	root, err := state.ResolveDir("")
	if err != nil {
		return err
	}
	sessions, err := worksession.Open(root)
	if err != nil {
		return err
	}
	main, err := sessions.Primary()
	if err != nil {
		return err
	}
	if main == "" {
		return errors.New("there is no main chat yet")
	}
	store, _, err := connectorSettings()
	if err != nil {
		return err
	}
	return store.Update(func(s *config.Settings) error {
		s.Desktop.Ask(config.ChatQuestion{ConversationID: main, At: time.Now().UTC(), Text: text})
		return nil
	})
}

func readSetupStatus(ctx context.Context, bridge connector.SubscriptionBridge, google bool) (setupStatus, error) {
	var status setupStatus
	_, settings, err := connectorSettings()
	if err != nil {
		return status, err
	}
	status.Model = settings.Defaults.Provider != ""
	have := map[string]bool{}
	brain := "codex"
	for _, descriptor := range settings.Connectors {
		if descriptor.Kind == connector.KindSubscription {
			have[descriptor.ID] = true
			if via, _, err := connector.ParseSubscriptionResource(descriptor.Resource); err == nil && descriptor.ID == "gmail" {
				brain = via
			}
		}
	}
	status.SubscriptionGoogle = true
	for _, service := range subscriptionServices {
		status.SubscriptionGoogle = status.SubscriptionGoogle && have[service.ID]
	}
	if google {
		status.Google = checkSubscriptionConnectors(ctx, bridge, brain)
	}
	root, err := state.ResolveDir("")
	if err != nil {
		return status, err
	}
	store, err := jobs.Open(root)
	if err != nil {
		return status, err
	}
	definitions, err := store.List()
	if err != nil {
		return status, err
	}
	for _, definition := range definitions {
		if definition.Enabled && (definition.AttentionDigest || strings.Contains(strings.ToLower(definition.Name), "brief")) {
			status.DailyBrief = true
		}
	}
	return status, nil
}

// addSubscriptionGoogle saves the Gmail and Calendar connections that work
// through the signed-in subscription (Codex or Claude Code). Saving again
// changes nothing; choosing the other subscription switches the route.
func addSubscriptionGoogle(brain string) error {
	store, settings, err := connectorSettings()
	if err != nil {
		return err
	}
	existing := map[string]connector.Descriptor{}
	for _, descriptor := range settings.Connectors {
		existing[descriptor.ID] = descriptor
	}
	changed := false
	for _, descriptor := range subscriptionDescriptors(brain) {
		if current, ok := existing[descriptor.ID]; ok {
			if current.Kind != connector.KindSubscription {
				return fmt.Errorf("a connection named %q already exists; remove it in Connections first", descriptor.ID)
			}
			if current.Resource == descriptor.Resource {
				continue
			}
			for index := range settings.Connectors {
				if settings.Connectors[index].ID == descriptor.ID {
					settings.Connectors[index] = descriptor
				}
			}
			changed = true
			continue
		}
		if err := descriptor.Validate(); err != nil {
			return err
		}
		settings.Connectors = append(settings.Connectors, descriptor)
		changed = true
	}
	if !changed {
		return nil
	}
	sort.Slice(settings.Connectors, func(left, right int) bool { return settings.Connectors[left].ID < settings.Connectors[right].ID })
	return store.Save(settings)
}
