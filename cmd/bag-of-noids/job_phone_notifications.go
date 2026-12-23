package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/privatefs"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

type phoneNotifications struct {
	topic     string
	origin    string
	tokenFile string
}

var phoneTopicPath = regexp.MustCompile(`^/[a-zA-Z0-9_-]{1,64}$`)
var phoneConversation = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$`)
var phoneToken = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,512}$`)

func loadPhoneNotifications() (*phoneNotifications, error) {
	topic := os.Getenv("BAG_OF_NOIDS_NTFY_URL")
	tokenFile := os.Getenv("BAG_OF_NOIDS_NTFY_TOKEN_FILE")
	if topic == "" && tokenFile == "" {
		return nil, nil
	}
	origin := os.Getenv("BAG_OF_NOIDS_COMPANION_ORIGIN")
	parse := func(value string) (*url.URL, bool) {
		u, err := url.Parse(value)
		return u, err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == ""
	}
	sink, sinkOK := parse(topic)
	companion, companionOK := parse(origin)
	if !sinkOK || !phoneTopicPath.MatchString(sink.EscapedPath()) || !companionOK || companion.Path != "" ||
		!filepath.IsAbs(tokenFile) {
		return nil, errors.New("phone alerts need an HTTPS ntfy topic, HTTPS companion origin and an absolute private token file")
	}
	config := &phoneNotifications{topic: topic, origin: origin, tokenFile: tokenFile}
	if _, err := config.token(); err != nil {
		return nil, err
	}
	return config, nil
}

func (p phoneNotifications) token() (string, error) {
	failed := errors.New("phone alert authentication requires a readable private ntfy token file")
	info, err := os.Lstat(p.tokenFile)
	if err != nil || !info.Mode().IsRegular() || privatefs.Check(p.tokenFile) != nil {
		return "", failed
	}
	dir, err := workspace.Open(filepath.Dir(p.tokenFile))
	if err != nil {
		return "", failed
	}
	raw, err := dir.ReadRegularFile(filepath.Base(p.tokenFile), 1024)
	value := strings.TrimSpace(string(raw))
	if err != nil || !phoneToken.MatchString(value) {
		return "", failed
	}
	return value, nil
}

func (p phoneNotifications) deliver(ctx context.Context, client *http.Client, store inbox.Store, now time.Time) error {
	entries, err := store.List(false, 0)
	if err != nil {
		return err
	}
	// Oldest first for new updates. Read and resolved entries already have a
	// human receipt. A snoozed eligible entry can surface when its snooze ends.
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		if (entry.Kind != "job" && entry.Kind != "job_health" && entry.Kind != "attention_digest") ||
			!entry.PhoneNotifiedAt.IsZero() || !entry.NeedsAttention(now) || !phoneConversation.MatchString(entry.OriginConversationID) ||
			(now.Sub(entry.CreatedAt) > 30*time.Minute && (entry.SnoozedUntil.IsZero() || now.Sub(entry.SnoozedUntil) > 30*time.Minute)) {
			continue
		}
		token, err := p.token()
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.topic, strings.NewReader("Open Bag of Noids to see a scheduled update."))
		if err != nil {
			return errors.New("could not prepare the phone notification")
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Title", "Bag of Noids")
		req.Header.Set("X-Click", p.origin+"/#chat="+url.QueryEscape(entry.OriginConversationID))
		req.Header.Set("Content-Type", "text/plain; charset=utf-8")
		response, err := client.Do(req)
		if err != nil {
			return errors.New("phone notification handoff could not be confirmed")
		}
		_ = response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return errors.New("the phone notification endpoint did not accept the update")
		}
		return store.MarkPhoneHandedOff(entry.ID, now)
	}
	return nil
}

func (p phoneNotifications) loop(ctx context.Context, store inbox.Store, out io.Writer) {
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	var lastIssue string
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			issue := ""
			if err := p.deliver(ctx, client, store, now); err != nil {
				issue = err.Error()
				if issue != lastIssue {
					_, _ = io.WriteString(out, "Phone alert deferred: "+issue+"\n")
				}
			}
			lastIssue = issue
		}
	}
}
