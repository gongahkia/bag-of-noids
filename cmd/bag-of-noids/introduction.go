package main

import (
	"errors"
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/filelock"
	"github.com/gongahkia/bag-of-noids/internal/memory"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"github.com/gongahkia/bag-of-noids/internal/personalization"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func introductionAction(stateDir string, store config.Store, a personalization.CatalogAction) (result personalization.CatalogResult) {
	result.RequestID = a.RequestID
	fail := func(err error) personalization.CatalogResult { result.Error = err.Error(); return result }
	release, err := lockIntroduction(stateDir)
	if err != nil {
		return fail(err)
	}
	defer release()
	settings, err := store.Load()
	if err != nil {
		return fail(err)
	}
	if len(a.Timezone) > 128 {
		return fail(errors.New("choose a valid timezone"))
	}
	if a.Timezone != "" {
		if _, err := time.LoadLocation(a.Timezone); err != nil {
			return fail(errors.New("choose a valid timezone"))
		}
	}
	memories, err := memory.Open(stateDir)
	if err != nil {
		return fail(err)
	}
	switch a.Action {
	case "intro_start":
		if settings.Desktop.Introduction != "" {
			break
		}
		if a.ConversationID == "" {
			return fail(errors.New("open a chat before starting your introduction"))
		}
		revision, err := memories.IntroductionRevision()
		if err != nil {
			return fail(err)
		}
		records, err := memories.List("", false)
		if err != nil {
			return fail(err)
		}
		known := knownBasics(records)
		question := ""
		switch {
		case known["profile.name"] == "":
			question = "What should I call you?"
		case known["profile.projects"] == "":
			question = "What’s keeping you busy at the moment?"
		}
		greeting := "Hi, I’m Bag of Noids. " + question
		if err := store.Update(func(s *config.Settings) error {
			if s.Desktop.Introduction != "" {
				return nil
			}
			if question == "" {
				s.Desktop.Introduction = "completed"
				return nil
			}
			s.Desktop.Introduction = "started"
			s.Desktop.IntroductionChat = &config.IntroductionChat{ConversationID: a.ConversationID, StartedAt: time.Now().UTC(), Greeting: greeting, Revision: revision}
			return nil
		}); err != nil {
			return fail(err)
		}
	case "intro_status":
		if a.Timezone != "" && settings.JobDefaults.Timezone == "Local" {
			if err := store.Update(func(s *config.Settings) error {
				if s.JobDefaults.Timezone == "Local" {
					s.JobDefaults.Timezone = a.Timezone
				}
				return nil
			}); err != nil {
				return fail(err)
			}
		}
	case "intro_open":
		if a.ConversationID == "" {
			return fail(errors.New("open a chat before looking over your details"))
		}
		revision, err := memories.IntroductionRevision()
		if err != nil {
			return fail(err)
		}
		records, err := memories.List("", false)
		if err != nil {
			return fail(err)
		}
		greeting := introductionReview(knownBasics(records), settings.JobDefaults.Timezone)
		if err := store.Update(func(s *config.Settings) error {
			s.Desktop.Introduction = "started"
			s.Desktop.IntroductionChat = &config.IntroductionChat{ConversationID: a.ConversationID, StartedAt: time.Now().UTC(), Greeting: greeting, Revision: revision, Review: true}
			return nil
		}); err != nil {
			return fail(err)
		}
	default:
		return fail(errors.New("unsupported introduction action"))
	}
	settings, err = store.Load()
	if err != nil {
		return fail(err)
	}
	result.Introduction = &personalization.Introduction{Status: settings.Desktop.Introduction, Timezone: settings.JobDefaults.Timezone}
	return result
}

// knownBasics is what is already remembered about the person, by subject.
func knownBasics(records []memory.Record) map[string]string {
	known := map[string]string{}
	for _, record := range records {
		subject := memory.CanonicalSubject(record.Subject)
		if record.GoalID == "" && record.Recallable() && (subject == "profile.name" || subject == "preference.tone" || subject == "profile.projects") {
			known[subject] = record.Text
		}
	}
	return known
}

// introductionReview opens a second look at saved details, asked for in Settings.
func introductionReview(known map[string]string, timezone string) string {
	if known["profile.name"] == "" && known["profile.projects"] == "" {
		return "What should I call you?"
	}
	details := map[string]string{}
	for subject, text := range known {
		text = strings.TrimPrefix(strings.TrimPrefix(text, "Name: "), "Reply style: ")
		details[subject] = boundedIntroduction(text, 400)
	}
	if timezone != "Local" {
		details["schedule.timezone"] = timezone
	}
	return "Here’s what I know about you:\n" + introductionList(details) + "\n\nWhat would you like to change?"
}

func lockIntroduction(stateDir string) (func(), error) {
	path := filepath.Join(stateDir, names.Data(stateDir))
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := filelock.OpenRootFile(root, ".introduction.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := filelock.Lock(file, filelock.Exclusive); err != nil {
		file.Close()
		return nil, err
	}
	return func() { _ = filelock.Unlock(file); _ = file.Close() }, nil
}
