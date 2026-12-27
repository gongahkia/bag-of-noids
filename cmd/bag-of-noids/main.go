package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/auth"
	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/keychain"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/state"
)

// These values are set for release builds with -ldflags. Development builds
// remain explicit rather than pretending to have a published version.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

const usage = `Bag of Noids backend runtime (bag-of-noids-runtime)

Start the local browser app with make run.
This binary provides private application services, not a command-line interface.
Use --version to inspect build information.`

func main() {
	names.AdoptEnvironment()
	applyMemoryLimit(os.Args[1:])
	// Connector secrets live in the Keychain (a private folder under tests).
	auth.ConnectorSecrets = keychain.ForProcess()
	extension.Secrets = auth.ConnectorSecrets
	if err := runRuntime(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Bag of Noids:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if !supportedPlatform(runtime.GOOS) {
		return fmt.Errorf("Bag of Noids supports Linux, macOS, and Windows; %s is not supported", runtime.GOOS)
	}
	if len(args) == 0 {
		return errors.New("the command-line interface is retired; start the browser app with make run")
	}
	if args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprintln(out, usage)
		return err
	}
	if len(args) == 2 && args[0] == "--mode" && args[1] == "acp" {
		return errors.New("ACP Code mode is retired; use Bag of Noids conversations or work-rpc for automation")
	}
	if args[0] == "--version" || args[0] == "-v" {
		_, err := fmt.Fprintf(out, "bag-of-noids %s (%s, %s)\n", version, commit, date)
		return err
	}

	if commandUsesPrivateData(args) {
		root, err := state.ResolveDir("")
		if err != nil {
			return err
		}
		release, err := state.Guard(root, false)
		if err != nil {
			return err
		}
		defer release()
	}
	switch args[0] {
	case "resume":
		if len(args) != 2 || !validIdentifier(args[1]) {
			return errors.New("usage: bag-of-noids resume <chat-id>")
		}
		return errors.New("open retained chats in the browser app")
	case "overview":
		return overviewCommand(args[1:], out)
	case "plugin-screen":
		return pluginScreenCommand(context.Background(), args[1:], os.Stdin, out)
	case "about-you":
		return aboutYouCommand(context.Background(), args[1:], os.Stdin, out)
	case "suggest-reply":
		return suggestReplyCommand(context.Background(), args[1:], os.Stdin, out)
	case "answer-noids":
		return answerNoidsCommand(context.Background(), args[1:], os.Stdin, out)
	case "noid-line":
		return noidLineCommand(context.Background(), args[1:], os.Stdin, out)
	case "setup":
		return setupCommand(args[1:], out)
	case "data":
		return dataCommand(args[1:], out)
	case "factory-reset":
		return factoryResetCommand(args[1:], out)
	case "usage":
		return usageCommand(args[1:], out)
	case "config", "-c":
		return configCommand(args[1:], out)
	case "agent", "-a":
		return agentFamilyCommand(args[1:], out)
	case "update", "-u":
		_, err := fmt.Fprintln(out, "Update the complete terminal package from https://github.com/gongahkia/bag-of-noids/releases. Finish active work and stop background services before switching installations; profiles are retained.")
		return err
	case "doctor", "-d":
		return doctor(args[1:], out)
	case "extension", "-e":
		return extensionCommand(args[1:], out)
	case "lsp", "-l":
		return lspCommand(args[1:], out)
	case "mcp", "-m":
		return mcpCommand(args[1:], out)
	case "job", "-j":
		return jobCommand(args[1:], out)
	case "provider", "-p":
		return providerCommand(args[1:], out)
	case "browser", "-b":
		return browserCommand(args[1:], out)
	case "desktop":
		return desktopCommand(args[1:], out)
	case "theme", "-t":
		return themeCommand(args[1:], out)
	case "learnings":
		return learningCommand(args[1:], out)
	case "goal", "goals":
		return goalCommand(args[1:], out)
	case "memory":
		return memoryCommand(args[1:], out)
	case "pilot":
		return pilotCommand(args[1:], out)
	case "note", "notes":
		return noteCommand(args[1:], out)
	case "skill", "skills":
		return skillCommand(args[1:], out)
	case "suggestion", "suggestions":
		return suggestionCommand(args[1:], out)
	case "work-rpc":
		return workHeadless(context.Background(), os.Stdin, out)
	case "ui-backend":
		if os.Getenv("BAG_OF_NOIDS_UI_BACKEND") != "1" || len(args) != 3 {
			return errors.New("ui-backend is an internal Bag of Noids transport")
		}
		return workInteractiveConversationForGoal(args[1], args[2])
	case "ui-maintenance-lease":
		return uiMaintenanceLease(os.Stdin, out)
	case "work", "-w":
		return workCommand(args[1:], out)
	case "acp":
		return errors.New("ACP Code mode is retired; use Bag of Noids conversations or work-rpc for automation")
	case "hook", "connector", "inbox", "snapshot", "inspect", "eval", "review", "export", "apply":
		return movedCommand(args[0])
	default:
		if isQuotedWorkRequest(args) {
			return workTask(args, out)
		}
		return fmt.Errorf("unknown command %q; run 'bag-of-noids --help'", args[0])
	}
}

func commandUsesPrivateData(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "memory", "note", "notes", "skill", "skills", "learnings", "suggestion", "suggestions":
		return true
	case "goal", "goals":
		return len(args) < 2 || args[1] != "chat"
	case "job", "-j":
		return len(args) < 2 || args[1] != "supervisor"
	case "work":
		if len(args) < 2 {
			return false
		}
		switch args[1] {
		case "feedback", "snapshot", "apply", "reconcile", "review", "answer", "steer", "stop", "cancel-task", "steer-task", "answer-task":
			return true
		}
	}
	return false
}

// isQuotedWorkRequest preserves useful unknown-command errors while making
// the documented, shell-quoted one-line Work request a direct entry point.
func isQuotedWorkRequest(args []string) bool {
	return len(args) == 1 && strings.ContainsAny(strings.TrimSpace(args[0]), " \t\r\n")
}

func supportedPlatform(goos string) bool {
	return goos == "linux" || goos == "darwin" || goos == "windows"
}

func isHelpArgument(value string) bool {
	return value == "--help" || value == "-h"
}
