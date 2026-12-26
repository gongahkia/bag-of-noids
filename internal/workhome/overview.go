package workhome

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/gongahkia/bag-of-noids/internal/basket"
	"github.com/gongahkia/bag-of-noids/internal/branding"
	"github.com/gongahkia/bag-of-noids/internal/filelock"
	"github.com/gongahkia/bag-of-noids/internal/goal"
	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/plugins"
	"github.com/gongahkia/bag-of-noids/internal/steering"
	"github.com/gongahkia/bag-of-noids/internal/suggestion"
	"github.com/gongahkia/bag-of-noids/internal/usage"
	"github.com/gongahkia/bag-of-noids/internal/workhistory"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

type OverviewItem struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Target     string `json:"target,omitempty"`
	GoalID     string `json:"goal_id,omitempty"`
	SourcePath string `json:"source_path,omitempty"`
	DecisionID int    `json:"decision_id,omitempty"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	// omitzero, not omitempty: a date in the year 1 reads as long overdue.
	At time.Time `json:"at,omitzero"`
	// Steered is "muted" or "raised" when the person's saved preferences
	// (internal/steering) plainly cover this item. Lists without a model,
	// such as the follow-up card, hide muted items and show raised ones first.
	Steered string `json:"steered,omitempty"`
	// Image is an optional picture for the follow-up card: a result's own
	// (inbox.ImageRef), or else the logo of a brand its title plainly names
	// (branding.Mentioned), as "brand:<id>". The web server turns it into a
	// same-origin picture or leaves the card without one.
	Image string `json:"image,omitempty"`
	// Body is the longer Markdown the follow-up card folds behind "More":
	// line breaks kept, at most BodyLimit runes. Detail stays one short line
	// for the terminal views that print it inline.
	Body string `json:"body,omitempty"`
}

// BodyLimit caps OverviewItem.Body.
const BodyLimit = 1200

type OverviewSection struct {
	ID      string         `json:"id"`
	Title   string         `json:"title"`
	Summary string         `json:"summary"`
	Total   int            `json:"total"`
	Items   []OverviewItem `json:"items"`
}
type Overview struct {
	At       time.Time         `json:"at"`
	Since    time.Time         `json:"since"`
	Reviewed bool              `json:"reviewed"`
	Sections []OverviewSection `json:"sections"`
}

func concise(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
	runes := []rune(strings.Join(strings.Fields(value), " "))
	if len(runes) > 240 {
		return string(runes[:240]) + "…"
	}
	return string(runes)
}

// longform keeps Markdown's line structure (trimmed lines, at most one blank
// line in a row) and drops other control characters.
func longform(value string) string {
	value = strings.Map(func(r rune) rune {
		if r == '\n' || !unicode.IsControl(r) {
			return r
		}
		if r == '\t' {
			return ' '
		}
		return -1
	}, value)
	var lines []string
	for _, line := range strings.Split(value, "\n") {
		line = strings.TrimRight(line, " ")
		if line == "" && (len(lines) == 0 || lines[len(lines)-1] == "") {
			continue
		}
		lines = append(lines, line)
	}
	runes := []rune(strings.TrimSpace(strings.Join(lines, "\n")))
	if len(runes) > BodyLimit {
		return strings.TrimSpace(string(runes[:BodyLimit])) + "…"
	}
	return string(runes)
}

// ReadOverview joins durable product facts without any model or connector call.
// Failed reads become explicit blockers, never empty or healthy sections.
func ReadOverview(ctx context.Context, stateDir string, supervisor bool, now time.Time) (Overview, error) {
	view := Overview{At: now.UTC(), Since: now.Add(-24 * time.Hour).UTC(), Sections: []OverviewSection{
		{ID: "changed", Title: "What changed", Items: []OverviewItem{}},
		{ID: "needs", Title: "What needs me", Items: []OverviewItem{}},
		{ID: "next", Title: "What happens next", Items: []OverviewItem{}},
		{ID: "blocked", Title: "What is blocked", Items: []OverviewItem{}},
		{ID: "delayed", Title: "Delayed checks", Items: []OverviewItem{}},
	}}
	var seen struct{ At time.Time }
	data, err := os.ReadFile(filepath.Join(stateDir, names.Data(stateDir), "overview", "seen.json"))
	if err == nil {
		err = json.Unmarshal(data, &seen)
		if err == nil && !seen.At.IsZero() {
			view.Since = seen.At
			view.Reviewed = true
		}
	}
	add := func(section int, item OverviewItem) {
		item.Title = concise(item.Title)
		item.Detail = concise(item.Detail)
		item.Body = longform(item.Body)
		view.Sections[section].Items = append(view.Sections[section].Items, item)
	}
	issue := func(area string, err error) {
		add(3, OverviewItem{ID: "read-" + area, Kind: "refresh", Title: "Could not read " + area, Detail: err.Error()})
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		issue("overview review time", err)
	}
	gs, err := goal.Open(stateDir)
	var goals []goal.Record
	if err == nil {
		goals, err = gs.List()
	}
	if err != nil {
		issue("goals", err)
	}
	for _, g := range goals {
		if err := ctx.Err(); err != nil {
			return Overview{}, err
		}
		if g.Status != goal.Active {
			continue
		}
		sourceInfo, sourceErr := os.Stat(g.SourcePath)
		sourceAvailable := sourceErr == nil && sourceInfo.IsDir()
		if !sourceAvailable {
			add(3, OverviewItem{ID: "source-" + g.ID, Kind: "source", SourcePath: g.SourcePath, Target: g.ID, GoalID: g.ID, Title: g.Title + ": source unavailable", Detail: "Review the source folder before continuing this goal."})
		}
		plan, err := gs.LoadPlan(g.ID)
		if err != nil {
			issue("plan for "+g.Title, err)
			continue
		}
		if !plan.NextReviewAt.IsZero() {
			section := 2
			if !plan.NextReviewAt.After(now) {
				section = 1
			}
			add(section, OverviewItem{ID: "review-" + g.ID, Kind: "plan", Target: g.ID, GoalID: g.ID, Title: "Review " + g.Title, Detail: "Scheduled goal review", At: plan.NextReviewAt})
		}
		nextAdded := false
		for _, step := range plan.Steps {
			if step.Status == goal.StepDone {
				continue
			}
			section := 2
			if step.Status == goal.StepBlocked {
				section = 3
			} else if !step.DueAt.IsZero() && !step.DueAt.After(now) {
				section = 1
			} else if step.DueAt.IsZero() && nextAdded {
				continue
			}
			add(section, OverviewItem{ID: "step-" + g.ID + "-" + step.ID, Kind: "plan", Target: g.ID, GoalID: g.ID, Title: g.Title + ": " + step.Title, Detail: "Step " + string(step.Status), At: step.DueAt})
			if section == 2 {
				nextAdded = true
			}
		}
		if sourceAvailable && !nextAdded && plan.NextReviewAt.IsZero() {
			add(2, OverviewItem{ID: "continue-" + g.ID, Kind: "goal", Target: g.ID, GoalID: g.ID, Title: "Continue " + g.Title, Detail: "Active goal · choose or review its next step"})
		}
	}
	is, err := inbox.Open(stateDir)
	var entries []inbox.Entry
	if err == nil {
		entries, err = is.List(false, 0)
	}
	if err != nil {
		issue("follow-up results", err)
	}
	schedules, schedulesErr := jobs.Open(stateDir)
	// Cancelling a task deletes its schedule; finishing one keeps it. What a
	// cancelled task left unread stays in the inbox but no longer needs anyone.
	cancelled := func(entry inbox.Entry) bool {
		if entry.JobID == "" || schedulesErr != nil {
			return false
		}
		_, err := schedules.Load(entry.JobID)
		return errors.Is(err, os.ErrNotExist)
	}
	for _, entry := range entries {
		item := OverviewItem{ID: "inbox-" + entry.ID, Kind: "inbox", Target: entry.ID, GoalID: entry.GoalID, Title: entry.Title, Detail: entry.Summary, At: entry.CreatedAt, Image: inbox.ImageRef(entry.Image)}
		if next := strings.TrimSpace(entry.NextStep); next != "" {
			gap := " "
			if strings.Contains(next, "\n") {
				gap = "\n" // a list or paragraphs start on their own line
			}
			item.Body = entry.Summary + "\n\n**Next:**" + gap + next
		} else if len([]rune(entry.Summary)) > 240 || strings.Contains(entry.Summary, "\n") {
			item.Body = entry.Summary
		}
		if entry.CreatedAt.After(view.Since) {
			add(0, item)
		}
		shown := entry.Reminder && !entry.DeliveredAt.IsZero() // a reminder already in the chat has done its job
		if entry.Kind != "attention_digest" && !shown && entry.NeedsAttention(now) && !cancelled(entry) {
			if !entry.SnoozedUntil.IsZero() {
				item.Detail = "Snooze ended · " + item.Detail
			}
			add(1, item)
		}
	}
	ss, err := suggestion.Open(stateDir)
	var proposals []suggestion.Record
	if err == nil {
		proposals, err = ss.List("pending")
	}
	if err != nil {
		issue("proposed changes", err)
	}
	for _, p := range proposals {
		add(1, OverviewItem{ID: "suggestion-" + p.ID, Kind: "suggestion", Target: p.ID, GoalID: p.GoalID, Title: "Review proposed " + p.Kind + ": " + p.Title, Detail: "Not active until you review and accept it", At: p.CreatedAt})
	}
	hs, err := workhistory.Open(stateDir)
	var history []workhistory.Record
	if err == nil {
		history, err = hs.List(0)
	}
	if err != nil {
		issue("Work history", err)
	}
	for _, run := range history {
		if run.Status != workhistory.Running && run.FinishedAt.After(view.Since) {
			add(0, OverviewItem{ID: "work-" + run.ID, Kind: "work", Target: run.ID, Title: run.ObjectiveSummary, Detail: "Work " + string(run.Status), At: run.FinishedAt})
		}
	}
	activity, err := workrun.ReadActivity(stateDir)
	if err != nil {
		issue("running Work", err)
	}
	for _, run := range activity.Runs {
		if run.LiveStatus != "active" {
			add(3, OverviewItem{ID: "interrupted-" + run.ID, Kind: "work", Target: run.ID, Title: run.Objective, Detail: "Interrupted Work · no live process confirmed", At: run.StartedAt})
			continue
		}
		if len(run.PendingDecisions) == 0 {
			add(2, OverviewItem{ID: "running-" + run.ID, Kind: "work", Target: run.ID, Title: run.Objective, Detail: "Work is running", At: run.StartedAt})
		}
		for _, decision := range run.PendingDecisions {
			if decision.LiveStatus != "active" {
				add(3, OverviewItem{ID: fmt.Sprintf("stale-decision-%s-%d", run.ID, decision.ID), Kind: "work", Target: run.ID, Title: run.Objective, Detail: "A retained decision has no confirmed live review. Inspect the Work record.", At: run.StartedAt})
				continue
			}
			add(1, OverviewItem{ID: fmt.Sprintf("decision-%s-%d", run.ID, decision.ID), Kind: "decision", Target: run.ID, DecisionID: decision.ID, Title: run.Objective, Detail: "Waiting for your " + decision.Kind + " response; open the exact review", At: run.StartedAt})
		}
	}
	checks, err := ReadChecks(stateDir, supervisor, now)
	if err != nil {
		issue("scheduled checks", err)
	}
	enabled := 0
	for _, check := range checks {
		if !check.Enabled || check.State == "goal paused" || check.State == "ended" ||
			check.State == "completed" && check.NextDue.IsZero() && check.OfflineSlot.IsZero() {
			continue
		}
		if check.State == "offline" {
			enabled++
		}
		item := OverviewItem{ID: "check-" + check.ID, Kind: "check", Target: check.ID, GoalID: check.GoalID, Title: check.Title, Detail: check.HealthLine(), At: check.NextDue}
		blocked := check.Issue != "" || check.State == "couldn't check" || check.State == "daily limit" || check.State == "shared limit"
		if blocked {
			blocker := item
			if check.Issue != "" {
				blocker.Detail = check.Issue + " · " + check.NextAction
			}
			add(3, blocker)
		}
		switch {
		case !check.MissedSlot.IsZero():
			item.At, item.Kind = check.MissedSlot, "check_delay"
			item.Detail = "A scheduled slot fell in a supervisor outage. This check is configured to skip missed slots."
			add(4, item)
		case check.State == "offline" && !check.OfflineSlot.IsZero() && !check.OfflineSlot.After(now):
			item.At, item.Kind = check.OfflineSlot, "check_delay"
			item.Detail = "The local supervisor is offline. No attempt has started for this slot."
			if check.CatchUp {
				item.Detail += " One catch-up is due when it resumes."
			}
			add(4, item)
		case !blocked && check.DueNow && check.NextDue.Before(now.Truncate(time.Minute)):
			item.Kind = "check_delay"
			item.Detail = "The check is overdue and this slot is awaiting admission."
			add(4, item)
		case !blocked && !check.NextDue.IsZero():
			add(2, item)
		}
	}
	if enabled > 0 && !supervisor {
		add(4, OverviewItem{ID: "supervisor", Kind: "recovery", Title: "Background checks are offline", Detail: fmt.Sprintf("%d checks are waiting for the local supervisor. Check results are unavailable for unobserved intervals.", enabled)})
	}
	ledger, err := usage.Open(stateDir)
	if err == nil {
		v, readErr := ledger.Snapshot(now)
		if readErr != nil {
			err = readErr
		} else {
			reason, detail := "", "Change it under Daily limit in Settings."
			switch {
			case v.Policy.Paused:
				reason, detail = "New messages are paused", "Resume them in Settings › Usage."
			case v.Policy.DailyRequests > 0 && v.Requests >= v.Policy.DailyRequests:
				reason = "Today’s limit is reached"
			case v.Policy.DailyTokens > 0 && v.Tokens >= v.Policy.DailyTokens:
				reason = "Today’s limit is reached"
			case v.Policy.ConcurrentRequests > 0 && v.ActiveRequests >= v.Policy.ConcurrentRequests:
				reason, detail = "Too much is running at once", "More starts as soon as something finishes."
			}
			if reason != "" {
				add(3, OverviewItem{ID: "usage", Kind: "usage", Title: reason, Detail: detail})
			}
		}
	}
	if err != nil {
		issue("shared usage", err)
	}
	// Restore receipts remain actionable when external projects were unavailable.
	if data, err := os.ReadFile(filepath.Join(stateDir, names.Data(stateDir), "data-control", "restored.json")); err == nil && len(data) > 0 && !restoreReviewDone(stateDir) {
		// Missing source folders are detected above for active goals. The receipt
		// points to mappings and recovery guidance for historical-only sources too.
		add(2, OverviewItem{ID: "restored", Kind: "data", Title: "Review this restored profile", Detail: "Set up providers, map missing sources, and review paused checks before enabling them."})
	}
	// Cards plugins show wait for the person until their time passes.
	if store, err := plugins.OpenCards(stateDir); err == nil {
		cards, readErr := store.Current(now)
		if readErr != nil {
			issue("plugin cards", readErr)
		}
		for _, card := range cards {
			item := OverviewItem{ID: card.ID, Kind: "plugin", Title: card.Title, Detail: card.Detail, Body: card.Body, At: card.Until}
			if card.Plugin == plugins.ClashPlugin && card.Tool != plugins.HostTool {
				item.Kind, item.Title = "clash", "Calendar clash: "+card.Title
			}
			add(1, item)
		}
	}
	// Questions from friends' bags wait for the person.
	if mine, err := basket.Open(stateDir, nil); err == nil {
		asked, readErr := mine.View()
		if readErr != nil {
			issue("friends’ bags", readErr)
		}
		names := map[string]string{}
		for _, friend := range asked.Friends {
			names[friend.ID()] = friend.Name
			if friend.State == basket.Waiting {
				add(1, OverviewItem{ID: "basket-" + friend.ID(), Kind: "basket", Title: friend.Name + " wants to join your basket", Detail: "Say yes or no in Settings → Friends’ bags.", At: friend.Since})
			}
		}
		for _, item := range asked.Incoming {
			title, detail := names[item.Friend]+" asks", item.Request.Words()
			if item.Request.Kind == basket.Gift {
				title, detail = names[item.Friend]+" sent you a plugin", item.Request.Text+". See what it does before you add it."
			}
			add(1, OverviewItem{ID: "basket-" + item.ID, Kind: "basket", Title: title, Detail: detail, At: item.Sent})
		}
		// An answer is news for a day.
		for _, item := range asked.Outgoing {
			if item.Reply != nil && now.Sub(item.Replied) < 24*time.Hour {
				add(1, OverviewItem{ID: "basket-" + item.ID, Kind: "basket", Title: names[item.Friend] + " answered", Detail: strings.Join(item.Answer(), " · "), At: item.Replied})
			}
		}
	}
	// So does a laptop that wants to pair, or a task from one that asks first.
	if mine, err := basket.OpenLaptops(stateDir, nil); err == nil {
		seen, readErr := mine.View()
		if readErr != nil {
			issue("your laptops", readErr)
		}
		for _, laptop := range seen.Laptops {
			if laptop.State == basket.Waiting {
				add(1, OverviewItem{ID: "laptop-" + laptop.ID(), Kind: "laptops", Title: laptop.Name + " wants to pair", Detail: "Say yes only if it shows " + laptop.Check + ".", At: laptop.Since})
			}
		}
		for _, work := range seen.Work {
			if work.State == basket.NeedsYes {
				add(1, OverviewItem{ID: "laptop-" + work.ID, Kind: "laptops", Title: seen.LaptopName(work.From) + " asks for a task: " + work.Task.Title, Detail: work.Task.Prompt, At: work.Sent})
			}
		}
	}
	steerOverview(&view, stateDir)
	for i := range view.Sections {
		for j := range view.Sections[i].Items {
			item := &view.Sections[i].Items[j]
			if item.Image == "" && !unsteerableKinds[item.Kind] {
				if id := branding.Mentioned(item.Title); id != "" {
					item.Image = "brand:" + id
				}
			}
		}
	}
	for i := range view.Sections {
		section := &view.Sections[i]
		sort.SliceStable(section.Items, func(a, b int) bool {
			x, y := section.Items[a], section.Items[b]
			if x.At.Equal(y.At) {
				return x.ID < y.ID
			}
			if i == 2 {
				if x.At.IsZero() {
					return false
				}
				if y.At.IsZero() {
					return true
				}
				return x.At.Before(y.At)
			}
			return x.At.After(y.At)
		})
		section.Total = len(section.Items)
		empty := []string{"No new retained results", "Nothing waiting for your review", "No scheduled next action", "No blockers found in the available records", "No known check delays"}
		section.Summary = empty[i]
		if section.Total > 0 {
			section.Summary = fmt.Sprintf("%d · %s", section.Total, section.Items[0].Title)
		}
		if len(section.Items) > 50 {
			section.Items = section.Items[:50]
		}
	}
	return view, ctx.Err()
}

// unsteerableKinds are problems (a failed read, a missing model or
// source, usage limits): a preference about topics must not hide those.
var unsteerableKinds = map[string]bool{"refresh": true, "model": true, "source": true, "usage": true, "recovery": true, "data": true}

func steerOverview(view *Overview, stateDir string) {
	store, err := steering.Open(stateDir)
	if err != nil {
		return
	}
	entries, err := store.List()
	if err != nil || len(entries) == 0 {
		return
	}
	for i := range view.Sections {
		for j := range view.Sections[i].Items {
			item := &view.Sections[i].Items[j]
			if unsteerableKinds[item.Kind] {
				continue
			}
			text := item.Title + " " + item.Detail
			if item.Kind == "clash" {
				text += " calendar clash conflict overlap"
			}
			switch steering.Judge(entries, text) {
			case steering.Muted:
				item.Steered = "muted"
			case steering.Raised:
				item.Steered = "raised"
			}
		}
	}
}

func MarkOverviewSeen(stateDir string, at time.Time) error {
	if at.IsZero() || at.After(time.Now().Add(time.Minute)) {
		return errors.New("invalid overview review time")
	}
	root := filepath.Join(stateDir, names.Data(stateDir), "overview")
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("overview state must be an ordinary directory")
	}
	directory, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer directory.Close()
	lock, err := filelock.OpenRootFile(directory, ".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = filelock.Lock(lock, filelock.Exclusive); err != nil {
		return err
	}
	defer filelock.Unlock(lock)
	var prior struct{ At time.Time }
	if data, err := os.ReadFile(filepath.Join(root, "seen.json")); err == nil {
		if err = json.Unmarshal(data, &prior); err != nil {
			return err
		}
	}
	if prior.At.After(at) {
		return nil
	}
	data, _ := json.Marshal(struct{ At time.Time }{at.UTC()})
	file, err := os.CreateTemp(root, ".seen-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err = file.Chmod(0600); err == nil {
		_, err = file.Write(data)
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), filepath.Join(root, "seen.json"))
}

func restoreReviewDone(root string) bool {
	_, err := os.Stat(filepath.Join(root, names.Data(root), "data-control", "restore-reviewed.json"))
	return err == nil
}
