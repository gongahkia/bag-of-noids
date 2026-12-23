package main

import (
	"encoding/json"
	"errors"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/gongahkia/bag-of-noids/internal/filelock"
	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/privatefs"
)

// The web app reads this file to tell paired phones about scheduled-job
// updates (web/phone-outbox.mjs). The supervisor has already applied the
// Notifications setting, quiet hours and mute rules when it writes here.
const phoneOutboxFile = "phone-outbox.json"

const phoneOutboxLimit = 50

type phoneOutboxItem struct {
	Seq          uint64 `json:"seq"`
	ID           string `json:"id"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	Conversation string `json:"conversation,omitempty"`
}

type phoneOutbox struct {
	Version int               `json:"version"`
	Next    uint64            `json:"next"`
	Items   []phoneOutboxItem `json:"items"`
}

// recordPhoneUpdate adds one delivered update. An update already listed is not
// added again, so desktop delivery retries do not notify the phone twice.
func recordPhoneUpdate(stateDir string, entry inbox.Entry) error {
	if entry.ID == "" {
		return errors.New("update has no id")
	}
	directory := filepath.Join(stateDir, names.Data(stateDir))
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()
	lock, err := filelock.OpenRootFile(root, ".phone-outbox-lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := filelock.Lock(lock, filelock.Exclusive); err != nil {
		return err
	}
	defer filelock.Unlock(lock)

	path := filepath.Join(directory, phoneOutboxFile)
	outbox := phoneOutbox{Version: 1, Next: 1}
	if data, err := os.ReadFile(path); err == nil {
		// A damaged file starts over rather than blocking notifications.
		if json.Unmarshal(data, &outbox) != nil || outbox.Version != 1 {
			outbox = phoneOutbox{Version: 1, Next: 1}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, item := range outbox.Items {
		if item.ID == entry.ID {
			return nil
		}
	}
	outbox.Items = append(outbox.Items, phoneOutboxItem{
		Seq: outbox.Next, ID: entry.ID, Title: boundedText(entry.Title, 120), Body: boundedText(entry.Summary, 240),
		Conversation: entry.OriginConversationID,
	})
	outbox.Next++
	if len(outbox.Items) > phoneOutboxLimit {
		outbox.Items = outbox.Items[len(outbox.Items)-phoneOutboxLimit:]
	}
	data, err := json.Marshal(outbox)
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".phone-outbox-*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return privatefs.Rename(temporary.Name(), path)
}

func boundedText(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut] + "…"
}
