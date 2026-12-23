package main

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/browser"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

var (
	openPageRequest     = regexp.MustCompile(`(?i)^(?:(?:can|could|would) you )?(?:please )?open (.+?)$`)
	browserQualifier    = regexp.MustCompile(`(?i) in (?:(?:noids|bag of noids)['’]s? |the |your )?browser$`)
	recentPageReference = regexp.MustCompile(`(?i)^(?:(?:that|the|last|previous|same) (?:link|site|page|website|url)(?: (?:we|you|i) (?:just )?(?:talked|mentioned|shared|sent)(?: about)?)?|it)$`)
	explicitPageURL     = regexp.MustCompile(`https?://[^\s<>"` + "`" + `]+`)
	barePageHost        = regexp.MustCompile(`(?i)^(?:localhost(?::[0-9]+)?|(?:[a-z0-9-]+\.)+[a-z][a-z0-9-]*(?::[0-9]+)?|127\.0\.0\.1(?::[0-9]+)?)(?:[/?#][^\s]*)?$`)
)

func requestedBrowserPage(text string, options workapp.RunOptions, recent []workrun.ConversationMessage) (string, bool) {
	if options.PlanFirst || options.ResumeCheckpoint || options.RefreshSource || options.ReplyToTaskID != "" || options.ReplyToUpdateID != "" ||
		len(options.Attachments)+len(options.Uploads)+len(options.Artifacts) > 0 ||
		options.Mode != "" && options.Mode != "auto" && options.Mode != "inspect" {
		return "", false
	}
	match := openPageRequest.FindStringSubmatch(strings.TrimSpace(text))
	if len(match) != 2 {
		return "", false
	}
	subject := strings.TrimRight(match[1], ".!?")
	qualified := browserQualifier.MatchString(subject)
	subject = strings.TrimSpace(browserQualifier.ReplaceAllString(subject, ""))
	if recentPageReference.MatchString(subject) {
		for i := len(recent) - 1; i >= 0; i-- {
			var found string
			for _, candidate := range explicitPageURL.FindAllString(recent[i].Text, 16) {
				target := browserPageURL(strings.TrimRight(candidate, ".,;!)[]"), false)
				if target == "" {
					continue
				}
				if found != "" && found != target {
					return "", true
				}
				found = target
			}
			if found != "" {
				return found, true
			}
			if browserQualifier.MatchString(recent[i].Text) {
				if target, _ := requestedBrowserPage(recent[i].Text, workapp.RunOptions{}, nil); target != "" {
					return target, true
				}
			}
		}
		return "", true
	}
	target := browserPageURL(subject, qualified)
	return target, qualified || target != ""
}

func browserPageURL(value string, allowBare bool) string {
	value = strings.Trim(value, "`<> ")
	if allowBare && barePageHost.MatchString(value) {
		value = "https://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil || len(value) > 2048 || strings.ContainsAny(value, " \t\r\n\x00\\") || parsed.User != nil || parsed.Host == "" {
		return ""
	}
	if _, err := browser.CanonicalOrigin(parsed.Scheme + "://" + parsed.Host); err != nil {
		return ""
	}
	return parsed.String()
}

func openRequestedBrowserPage(ctx context.Context, stateDir, conversation, target string) workapp.RunResult {
	result := workapp.RunResult{ApplicationOnly: true, ConversationID: conversation}
	if target == "" {
		result.FinalText = "Which webpage should I open? Send me its URL."
		return result
	}
	store, err := browser.Open(stateDir)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	if status := browser.Runtime(store); !status.Installed {
		screen, err := browserControlScreen(ctx, store, "")
		if err != nil {
			result.Error = err.Error()
			return result
		}
		result.AppScreen, result.AppScreenFamily = &screen, "browser"
		for i, button := range screen.Actions {
			if button.Action == "install" {
				screen.Actions[i].Label = "Install browser and open page"
				screen.Actions[i].Action = "install-open"
				screen.Actions[i].Args = []string{target}
			}
		}
		result.FinalText = "Yes. Install Noids’ browser once to open this page."
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	parsed, _ := url.Parse(target)
	if _, err := browser.ResolveOrigin(ctx, parsed.Scheme+"://"+parsed.Host, nil); err != nil {
		result.Error = err.Error()
		return result
	}
	_, err = openManagedBrowserAt(ctx, store, stateDir, browser.StartOptions{Headed: true, Paused: true}, target)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			result.Error = "The private browser did not open the page in time."
		} else {
			result.Error = err.Error()
		}
		return result
	}
	result.FinalText = "Opened the page in Noids’ private browser. Agent access is paused."
	return result
}
