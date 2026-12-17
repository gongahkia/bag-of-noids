package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/dependency"
	"github.com/gongahkia/hot-cross-buns/internal/model"
	"github.com/gongahkia/hot-cross-buns/internal/sandbox"
	"github.com/gongahkia/hot-cross-buns/internal/state"
	"github.com/gongahkia/hot-cross-buns/internal/uisnapshot"
)

type doctorFacts struct {
	Repository, Provider, Authentication, AuthenticationStatus string
	Sandbox, WebSearch, SuggestionDirectory                    string
	SandboxAvailable, WebSearchConfigured                      bool
	Dependencies                                               []dependency.Status
	Suggestions                                                []string
}

func inspectDoctor(arguments []string) (doctorFacts, error) {
	var facts doctorFacts
	flags := flag.NewFlagSet("doctor", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	defaults, err := configuredDefaults()
	if err != nil {
		return facts, err
	}
	defaultProvider := defaults.Provider
	if configured := os.Getenv("HOT_CROSS_BUNS_PROVIDER"); configured != "" {
		defaultProvider = configured
	}
	if defaultProvider == "" {
		defaultProvider = string(model.OpenAI)
	}
	providerName := flags.String("provider", defaultProvider, "provider to inspect")
	if err := flags.Parse(arguments); err != nil {
		return facts, err
	}
	if len(flags.Args()) != 0 {
		return facts, errors.New("doctor does not accept positional arguments")
	}
	settings, err := loadSettings()
	if err != nil {
		return facts, err
	}
	custom, customProvider := configuredCustomProvider(settings, *providerName)
	provider := model.Provider("")
	if !customProvider {
		provider, err = model.ParseProvider(*providerName)
		if err != nil {
			return facts, err
		}
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		return facts, fmt.Errorf("get working directory: %w", err)
	}
	repository, err := gitRepositoryRoot(workingDirectory)
	gitStatus := "not detected"
	if err == nil {
		gitStatus = "detected"
	}
	authentication, authenticationStatus, err := inspectProviderAuth(custom, customProvider, provider)
	if err != nil {
		return facts, err
	}
	sandboxStatus, sandboxErr := sandbox.StrictAvailability()
	if sandboxErr != nil {
		sandboxStatus = "unavailable: " + sandboxErr.Error()
	}
	providerDisplay := string(provider)
	if customProvider {
		providerDisplay = custom.ID
	}
	searchCredentials, credentialsErr := hotCrossBunsCredentials()
	if credentialsErr != nil {
		return facts, credentialsErr
	}
	searchState, err := state.ResolveDir("")
	if err != nil {
		return facts, err
	}
	searchProvider, searchErr := configuredWebSearch(settings, searchCredentials, searchState).SearchStatus()
	facts = doctorFacts{Repository: gitStatus, Provider: providerDisplay, Authentication: authentication,
		AuthenticationStatus: authenticationStatus, Sandbox: sandboxStatus, SandboxAvailable: sandboxErr == nil,
		WebSearchConfigured: searchProvider != "" && searchErr == nil,
		Dependencies:        dependency.Detect()}
	facts.WebSearch = "not configured (open Settings → Search)"
	if facts.WebSearchConfigured {
		facts.WebSearch = "configured; provider: " + searchProvider + "; review web access in chat"
	} else if searchErr != nil {
		facts.WebSearch = "configuration error: " + searchErr.Error()
	}
	facts.SuggestionDirectory = workingDirectory
	if gitStatus == "detected" {
		facts.SuggestionDirectory = repository
	}
	facts.Suggestions = suggestedVerificationCommands(facts.SuggestionDirectory)
	return facts, nil
}

func doctor(arguments []string, out io.Writer) error {
	facts, err := inspectDoctor(arguments)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Repository: %s\nProvider: %s\nAuthentication (%s): %s\nStrict sandbox: %s\nWeb search: %s\n", facts.Repository, facts.Provider, facts.Authentication, facts.AuthenticationStatus, facts.Sandbox, facts.WebSearch); err != nil {
		return err
	}
	if err := writeDependencyDoctor(out, facts.Dependencies); err != nil {
		return err
	}
	for _, suggestion := range facts.Suggestions {
		if _, err := fmt.Fprintf(out, "Suggested verification: %s\n", suggestion); err != nil {
			return err
		}
	}
	if facts.Repository != "detected" {
		_, err := fmt.Fprintln(out, "Run Hot Cross Buns from a Git checkout.")
		return err
	}
	return nil
}

func doctorResult(arguments []string) (*uisnapshot.Result, error) {
	facts, err := inspectDoctor(arguments)
	if err != nil {
		return nil, err
	}
	result := &uisnapshot.Result{Kind: "report", Title: "Hot Cross Buns doctor", Sections: []uisnapshot.ResultSection{{
		Title: "Environment", Fields: []uisnapshot.Field{
			{Label: "Repository", Value: facts.Repository, Tone: doctorTone(facts.Repository == "detected", true)},
			{Label: "Provider", Value: facts.Provider},
			{Label: "Authentication (" + facts.Authentication + ")", Value: facts.AuthenticationStatus, Tone: doctorTone(facts.AuthenticationStatus == "stored" || facts.AuthenticationStatus == "set in environment" || facts.AuthenticationStatus == "not required", true)},
			{Label: "Strict sandbox", Value: facts.Sandbox, Tone: doctorTone(facts.SandboxAvailable, true)},
			{Label: "Web search", Value: facts.WebSearch, Tone: doctorTone(facts.WebSearchConfigured, false)},
		},
	}, {Title: "Dependencies"}}}
	for _, status := range facts.Dependencies {
		usable := status.Installed && (status.ID != "node" || supportedNodeTools(status.Path))
		state := "installed"
		if !status.Installed {
			state = "missing"
		} else if !usable {
			state = "unsupported version"
		}
		role := "optional"
		if status.Required {
			role = "required"
		}
		detail := role + " for " + status.Purpose
		if !usable {
			if status.HelpURL != "" {
				detail += "\nOfficial source: " + status.HelpURL
			}
			if status.Instructions != nil {
				detail += "\n" + strings.Join(status.Instructions(runtime.GOOS), "\n")
			}
		}
		result.Sections[1].Items = append(result.Sections[1].Items, uisnapshot.ResultItem{Label: status.Name, Detail: detail, State: state, Tone: doctorTone(usable, role == "required")})
	}
	result.Sections = append(result.Sections, uisnapshot.ResultSection{Title: "Next steps"})
	for _, suggestion := range facts.Suggestions {
		result.Sections[len(result.Sections)-1].Items = append(result.Sections[len(result.Sections)-1].Items, uisnapshot.ResultItem{Label: suggestion})
	}
	if facts.Repository != "detected" {
		result.Sections[len(result.Sections)-1].Lines = append(result.Sections[len(result.Sections)-1].Lines, "Run Hot Cross Buns from a Git checkout.")
	}
	return result, nil
}

func doctorTone(healthy, required bool) string {
	if healthy {
		return "success"
	}
	if required {
		return "error"
	}
	return "warning"
}

func inspectProviderAuth(custom config.CustomProvider, customProvider bool, provider model.Provider) (string, string, error) {
	authentication := "Hot Cross Buns credential"
	if customProvider {
		if custom.APIKeyEnv == "" {
			authentication = "no API key"
		} else {
			authentication = "API key from " + custom.APIKeyEnv
		}
	} else if model.SupportsAPIKeyLogin(provider) {
		authentication += " or " + model.CredentialHint(provider)
	}
	authenticationStatus := "missing"
	if customProvider {
		if custom.APIKeyEnv == "" {
			authenticationStatus = "not required"
		} else if strings.TrimSpace(os.Getenv(custom.APIKeyEnv)) != "" {
			authenticationStatus = "set in environment"
		}
		return authentication, authenticationStatus, nil
	}
	if !model.SupportsDirect(provider) {
		return authentication, "unsupported", nil
	}
	credentials, err := hotCrossBunsCredentials()
	if err != nil {
		return "", "", err
	}
	credential, stored, err := credentials.Read(string(provider))
	if err != nil {
		return "", "", err
	}
	switch {
	case stored && credential.Expired(time.Now()):
		authenticationStatus = "expired"
	case stored && credential.IsAPIKey():
		authenticationStatus = "stored"
	case model.SupportsAPIKeyLogin(provider) && model.APIKeyEnvironment(provider) != "" && os.Getenv(model.APIKeyEnvironment(provider)) != "":
		authenticationStatus = "set in environment"
	}
	return authentication, authenticationStatus, nil
}
