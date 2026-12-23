// Package jobs stores and schedules durable unattended Bag of Noids Work definitions.
package jobs

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/filelock"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"github.com/gongahkia/bag-of-noids/internal/privatefs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/projectcapture"
	"github.com/gongahkia/bag-of-noids/internal/snapshot"
	"github.com/gongahkia/bag-of-noids/internal/tools"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/robfig/cron/v3"
)

const Version = 2

type Definition struct {
	AttentionDigest      bool                      `json:"attention_digest,omitempty"`
	PersonalContext      bool                      `json:"personal_context,omitempty"`
	RecentUpdates        bool                      `json:"recent_task_updates,omitempty"`
	AccountTrigger       *AccountTrigger           `json:"account_trigger,omitempty"`
	RuntimeAccountEvent  string                    `json:"-"`
	RuntimeRecallTerms   string                    `json:"-"`
	Reminder             bool                      `json:"reminder,omitempty"`
	Trigger              *EventTrigger             `json:"trigger,omitempty"`
	RuntimeEvents        []InputEvent              `json:"-"`
	RuntimeScheduledAt   time.Time                 `json:"-"`
	RunAt                time.Time                 `json:"run_at,omitzero"`
	StartsAt             time.Time                 `json:"starts_at,omitzero"`
	EndsAt               time.Time                 `json:"ends_at,omitzero"`
	OriginConversationID string                    `json:"origin_conversation_id,omitempty"`
	Limits               agent.Limits              `json:"limits"`
	WebOrigins           []string                  `json:"web_origins,omitempty"`
	Project              *projectcapture.Bundle    `json:"project_configuration,omitempty"`
	SnapshotID           string                    `json:"snapshot_id,omitempty"`
	Code                 workrun.CodePolicy        `json:"code_policy,omitempty"`
	EnableCode           bool                      `json:"enable_code,omitempty"`
	Version              int                       `json:"version"`
	ID                   string                    `json:"id"`
	Name                 string                    `json:"name"`
	GoalID               string                    `json:"goal_id,omitempty"`
	Enabled              bool                      `json:"enabled"`
	Schedule             string                    `json:"schedule"`
	Timezone             string                    `json:"timezone"`
	Missed               string                    `json:"missed"`
	SourcePath           string                    `json:"source_path"`
	RefreshSnapshot      bool                      `json:"refresh_snapshot"`
	ChangeOnly           bool                      `json:"change_only,omitempty"`
	GoalWatch            bool                      `json:"goal_watch,omitempty"`
	PollMinutes          int                       `json:"poll_minutes,omitempty"`
	AlertWhen            string                    `json:"alert_when,omitempty"`
	MaxChecksPerDay      int                       `json:"max_checks_per_day,omitempty"`
	WatchSources         []WatchSource             `json:"watch_sources,omitempty"`
	RuntimeWatchChanges  []WatchChange             `json:"-"`
	RuntimeWatchItems    []WatchItem               `json:"-"`
	WatchURL             string                    `json:"watch_url,omitempty"`
	RuntimeWatchPage     *tools.PublicPage         `json:"-"`
	Objective            string                    `json:"objective"`
	Provider             string                    `json:"provider,omitempty"`
	Model                string                    `json:"model,omitempty"`
	Mode                 action.Mode               `json:"mode"`
	Contract             artifact.Contract         `json:"contract"`
	ConnectorIDs         []string                  `json:"connector_ids,omitempty"`
	OAuthRefreshPins     map[string]string         `json:"oauth_refresh_pins,omitempty"`
	OAuthAccountPins     map[string]string         `json:"oauth_account_pins,omitempty"`
	CredentialPins       map[string]string         `json:"credential_pins,omitempty"`
	ReadOperations       map[string][]string       `json:"read_operations,omitempty"`
	Routine              *workrun.RoutineReference `json:"routine,omitempty"`
	MaxSteps             int                       `json:"max_steps"`
	CreatedAt            time.Time                 `json:"created_at"`
	UpdatedAt            time.Time                 `json:"updated_at"`
	LastScheduledAt      time.Time                 `json:"last_scheduled_at,omitempty"`
}

// WatchSource is a user-selected read surface for a polled goal watch. It
// never grants authority beyond the configured connector's read permissions.
type WatchSource struct {
	ConnectorID string `json:"connector_id"`
	Operation   string `json:"operation"`
	Query       string `json:"query,omitempty"`
	Days        int    `json:"days,omitempty"`
	CalendarID  string `json:"calendar_id,omitempty"`
}

// WatchItem retains a content fingerprint and bounded source identifier, not
// the contents of a private connected result.
type WatchItem struct {
	Source string `json:"source"`
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
}

type WatchChange struct {
	Source string `json:"source"`
	ID     string `json:"id"`
	Kind   string `json:"kind"`
}

// WatchDecision is the retained, host-checked reason for surfacing or quieting
// a goal watch. Status is quiet, attention, or review.
type WatchDecision struct {
	Continuation string    `json:"continuation,omitempty"`
	NextCheckAt  time.Time `json:"next_check_at,omitempty"`
	NextStepID   string    `json:"next_step_id,omitempty"`
	Status       string    `json:"status"`
	Summary      string    `json:"summary"`
	NextStep     string    `json:"next_step,omitempty"`
	Rationale    string    `json:"rationale,omitempty"`
	Evidence     []string  `json:"evidence,omitempty"`
	ChangeIDs    []string  `json:"change_ids,omitempty"`
	Urgent       bool      `json:"urgent,omitempty"`
}

// WatchCursor is a bounded provider checkpoint for one selected source. It
// contains no message content and is valid only with the attempt's definition.
type WatchCursor struct {
	Source      string    `json:"source"`
	ScopeSHA256 string    `json:"scope_sha256"`
	HistoryID   string    `json:"history_id"`
	FullSyncAt  time.Time `json:"full_sync_at"`
}

type Attempt struct {
	AccountTriggerDone       bool           `json:"account_trigger_done,omitempty"`
	AccountTriggerIDs        []string       `json:"account_trigger_ids,omitempty"`
	InputEvents              []InputEvent   `json:"input_events,omitempty"`
	LimitReason              string         `json:"limit_reason,omitempty"`
	Runs                     []RunReference `json:"runs,omitempty"`
	Version                  int            `json:"version"`
	ID                       string         `json:"id"`
	JobID                    string         `json:"job_id"`
	DefinitionSHA256         string         `json:"definition_sha256"`
	ScheduledAt              time.Time      `json:"scheduled_at"`
	StartedAt                time.Time      `json:"started_at"`
	FinishedAt               time.Time      `json:"finished_at"`
	Try                      int            `json:"try"`
	Status                   string         `json:"status"`
	Conversation             string         `json:"conversation_id,omitempty"`
	Revision                 string         `json:"revision_id,omitempty"`
	BundlePath               string         `json:"bundle_path,omitempty"`
	Summary                  string         `json:"summary,omitempty"`
	Image                    string         `json:"image,omitempty"`
	ResultSHA256             string         `json:"result_sha256,omitempty"`
	InputSHA256              string         `json:"input_sha256,omitempty"`
	WatchAttention           bool           `json:"watch_attention,omitempty"`
	WatchDecision            *WatchDecision `json:"watch_decision,omitempty"`
	Urgent                   bool           `json:"urgent,omitempty"`
	WatchItems               []WatchItem    `json:"watch_items,omitempty"`
	WatchChanges             []WatchChange  `json:"watch_changes,omitempty"`
	WatchCursors             []WatchCursor  `json:"watch_cursors,omitempty"`
	NotificationPolicySHA256 string         `json:"notification_policy_sha256,omitempty"`
	Error                    string         `json:"error,omitempty"`
}

type RunReference struct {
	Try          int    `json:"try"`
	RunID        string `json:"run_id"`
	Conversation string `json:"conversation_id,omitempty"`
	Revision     string `json:"revision_id,omitempty"`
	BundlePath   string `json:"bundle_path,omitempty"`
	Error        string `json:"error,omitempty"`
}

// RecordRun retains each retry's stable Work identity before and after execution.
func (s Store) RecordRun(attempt Attempt, run RunReference) error {
	if invalidID(attempt.ID) || invalidID(attempt.JobID) || invalidID(run.RunID) || run.Try < 1 || run.Try > 3 {
		return errors.New("invalid job run reference")
	}
	return writeJSON(filepath.Join(s.root, "history", attempt.JobID, attempt.ID, fmt.Sprintf("try-%d.json", run.Try)), run)
}

type intent struct {
	InputEvents      []InputEvent `json:"input_events,omitempty"`
	Version          int          `json:"version"`
	ExecutionID      string       `json:"execution_id"`
	DefinitionSHA256 string       `json:"definition_sha256"`
	ScheduledAt      time.Time    `json:"scheduled_at"`
	StartedAt        time.Time    `json:"started_at"`
	Definition       Definition   `json:"definition"`
}

type lifecycleEvent struct {
	Version int       `json:"version"`
	Status  string    `json:"status"`
	At      time.Time `json:"at"`
	Try     int       `json:"try,omitempty"`
	Error   string    `json:"error,omitempty"`
}

type Store struct{ root string }

func Open(stateDir string) (Store, error) {
	if strings.TrimSpace(stateDir) == "" {
		return Store{}, errors.New("job state directory is required")
	}
	absolute, err := filepath.Abs(stateDir)
	if err != nil {
		return Store{}, err
	}
	root := filepath.Join(absolute, names.Data(absolute), "jobs")
	for _, directory := range []string{root, filepath.Join(root, "definitions"), filepath.Join(root, "history")} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			return Store{}, err
		}
		if err := os.Chmod(directory, 0o700); err != nil {
			return Store{}, err
		}
	}
	return Store{root: root}, nil
}

func (s Store) Root() string { return s.root }

func (s Store) Save(definition Definition) (Definition, error) {
	unlock, err := s.lockDefinitions()
	if err != nil {
		return Definition{}, err
	}
	defer unlock()
	return s.save(definition)
}

// CreateOnce retains a host-bound identity across repeated delivery of one
// creation request without reviving an edited or paused existing task.
func (s Store) CreateOnce(definition Definition) (Definition, error) {
	unlock, err := s.lockDefinitions()
	if err != nil {
		return Definition{}, err
	}
	defer unlock()
	prior, err := s.Load(definition.ID)
	if err == nil {
		definition.CreatedAt = prior.CreatedAt
		expected, _ := definition.PolicyDigest()
		actual, _ := prior.PolicyDigest()
		if expected != actual {
			return Definition{}, errors.New("this schedule creation already exists with different settings; inspect it before editing")
		}
		return prior, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return Definition{}, err
	}
	return s.save(definition)
}

// SaveReviewed rejects a concurrent policy edit while preserving scheduler
// bookkeeping that may have advanced while the user reviewed the agreement.
func (s Store) SaveReviewed(definition Definition, expected string) (Definition, error) {
	unlock, err := s.lockDefinitions()
	if err != nil {
		return Definition{}, err
	}
	defer unlock()
	prior, err := s.Load(definition.ID)
	if err != nil {
		return Definition{}, err
	}
	digest, err := prior.PolicyDigest()
	if err != nil {
		return Definition{}, err
	}
	if expected == "" || digest != expected {
		return Definition{}, errors.New("this check changed while you edited it; refresh and review it again")
	}
	definition.CreatedAt, definition.LastScheduledAt = prior.CreatedAt, prior.LastScheduledAt
	return s.save(definition)
}

func (s Store) lockDefinitions() (func(), error) {
	file, err := os.OpenFile(filepath.Join(s.root, ".definitions.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := filelock.Lock(file, filelock.Exclusive); err != nil {
		file.Close()
		return nil, err
	}
	return func() { _ = filelock.Unlock(file); _ = file.Close() }, nil
}

func (s Store) save(definition Definition) (Definition, error) {
	now := time.Now().UTC()
	if definition.Version == 0 {
		definition.Version = Version
	}
	if definition.ID == "" {
		definition.ID = newID("job")
	}
	if definition.Timezone == "" {
		definition.Timezone = "Local"
	}
	if definition.Missed == "" {
		definition.Missed = "run_once"
	}
	if definition.Mode == "" {
		definition.Mode = action.Draft
	}
	if definition.MaxSteps == 0 {
		definition.MaxSteps = 24
	}
	if definition.CreatedAt.IsZero() {
		definition.CreatedAt = now
	}
	definition.UpdatedAt = now
	if err := definition.Validate(); err != nil {
		return Definition{}, err
	}
	if !definition.RefreshSnapshot && definition.SnapshotID == "" {
		source, err := snapshot.Create(definition.SourcePath, filepath.Dir(filepath.Dir(s.root)), snapshot.Options{})
		if err != nil {
			return Definition{}, err
		}
		definition.SnapshotID = source.ID
		project, err := projectcapture.Capture(definition.SourcePath, definition.Code.Scopes, definition.Code.Profile, definition.Code.Capabilities)
		if err != nil {
			return Definition{}, err
		}
		definition.Project = &project
	}
	if err := writeJSON(filepath.Join(s.root, "definitions", definition.ID+".json"), definition); err != nil {
		return Definition{}, err
	}
	return definition, nil
}

func (d Definition) Validate() error {
	if !d.EndsAt.IsZero() && !d.StartsAt.IsZero() && !d.EndsAt.After(d.StartsAt) {
		return errors.New("schedule end must follow its start; end boundaries are exclusive")
	}
	if !d.RunAt.IsZero() && (d.BeforeStart(d.RunAt) || d.Expired(d.RunAt)) {
		return errors.New("one-time execution must fall within its start/end window")
	}
	if d.OriginConversationID != "" && (len(d.OriginConversationID) > 96 || invalidID(d.OriginConversationID)) {
		return errors.New("invalid job originating conversation")
	}
	if (d.Version != 1 && d.Version != Version) || invalidID(d.ID) || strings.TrimSpace(d.Name) == "" || len(d.Name) > 128 || strings.ContainsAny(d.Name, "\x00\r\n") || strings.TrimSpace(d.SourcePath) == "" || !filepath.IsAbs(d.SourcePath) || filepath.Clean(d.SourcePath) != d.SourcePath || strings.ContainsRune(d.SourcePath, 0) || strings.TrimSpace(d.Objective) == "" || len(d.Objective) > 64*1024 || strings.ContainsRune(d.Objective, 0) {
		return errors.New("job identity is invalid")
	}
	if d.CreatedAt.IsZero() || d.UpdatedAt.IsZero() || d.UpdatedAt.Before(d.CreatedAt) || len(d.Schedule) > 256 || len(d.Provider) > 128 || len(d.Model) > 512 || strings.ContainsAny(d.Provider+d.Model, "\x00\r\n") {
		return errors.New("job metadata is invalid")
	}
	if d.GoalID != "" && (len(d.GoalID) != 29 || !strings.HasPrefix(d.GoalID, "goal-") || invalidID(d.GoalID)) {
		return errors.New("job goal ID is invalid")
	}
	if d.GoalID != "" {
		if _, err := hex.DecodeString(d.GoalID[5:]); err != nil {
			return errors.New("job goal ID is invalid")
		}
	}
	if d.Mode != action.Inspect && d.Mode != action.Draft {
		return errors.New("scheduled jobs may only inspect or draft")
	}
	if d.RecentUpdates && (!d.PersonalContext || d.AlertWhen == "" || d.Schedule == "" && d.Trigger == nil) {
		return errors.New("recent task updates require reviewed personal context and a recurring notification condition")
	}
	if d.PersonalContext && (d.Reminder || d.AttentionDigest) {
		return errors.New("personal context requires a scheduled Work task")
	}
	if d.AttentionDigest && (d.Schedule == "" || d.Mode != action.Inspect || d.Trigger != nil || d.AccountTrigger != nil ||
		d.Reminder || d.GoalID != "" || d.GoalWatch || d.ChangeOnly || d.EnableCode || d.Routine != nil || d.AlertWhen != "" || d.WatchURL != "" ||
		len(d.ConnectorIDs)+len(d.WebOrigins)+len(d.Contract.Artifacts) != 0 || d.Contract.AllowOptionalArtifacts) {
		return errors.New("an attention digest requires a recurring timer and local attention records only")
	}
	if d.Reminder && (d.RunAt.IsZero() || d.Mode != action.Inspect || d.Trigger != nil || d.GoalWatch || d.ChangeOnly ||
		d.EnableCode || d.Routine != nil || d.AlertWhen != "" || d.WatchURL != "" || len(d.ConnectorIDs)+len(d.WebOrigins)+len(d.Contract.Artifacts) != 0 ||
		d.Contract.AllowOptionalArtifacts || len(d.Objective) > 128 || strings.ContainsAny(d.Objective, "\r\n")) {
		return errors.New("a reminder requires a single time and literal text without Work capabilities")
	}
	if d.Contract.AllowOptionalArtifacts && d.Mode != action.Draft {
		return errors.New("optional scheduled drafts require draft mode")
	}
	if err := d.validateAccountTrigger(); err != nil {
		return err
	}
	if d.Routine != nil {
		if err := d.Routine.Validate(); err != nil {
			return err
		}
	}
	if len(d.ReadOperations) > 16 || len(d.CredentialPins) > 16 {
		return errors.New("too many scheduled access bindings")
	}
	for id, operations := range d.ReadOperations {
		if len(operations) < 1 || len(operations) > 64 {
			return errors.New("choose 1–64 read operations per scheduled source")
		}
		found := false
		for _, selected := range d.ConnectorIDs {
			found = found || selected == id
		}
		if !found {
			return errors.New("scheduled read scope requires a selected source")
		}
		seen := map[string]bool{}
		for _, operation := range operations {
			if operation == "" || len(operation) > 128 || strings.ContainsAny(operation, "\x00\r\n") || seen[operation] {
				return errors.New("invalid or duplicated scheduled operation")
			}
			seen[operation] = true
		}
	}
	if d.Contract.Normalize().ExternalActions == action.Approve {
		return errors.New("scheduled jobs cannot approve external actions")
	}
	if err := d.Contract.Validate(); err != nil {
		return fmt.Errorf("job outcome contract: %w", err)
	}
	if d.Missed != "skip" && d.Missed != "run_once" {
		return errors.New("job missed policy must be skip or run_once")
	}
	if d.MaxSteps < 1 || d.MaxSteps > 1_000 || len(d.ConnectorIDs) > 16 {
		return errors.New("job execution limits are invalid")
	}
	if d.ChangeOnly && (!d.RefreshSnapshot || len(d.WebOrigins) > 0 || len(d.ConnectorIDs) > 0 && len(d.WatchSources) == 0) {
		return errors.New("change-only jobs require refreshed local source and only bounded watch connector reads")
	}
	if d.WatchURL != "" {
		canonical, err := tools.PublicHTTPURL(d.WatchURL)
		if err != nil || canonical != d.WatchURL || len(canonical) > 2048 {
			return errors.New("choose an exact public HTTPS page to watch")
		}
		if d.Schedule == "" || d.Mode != action.Inspect || strings.TrimSpace(d.AlertWhen) == "" || d.Trigger != nil || d.GoalID != "" ||
			d.GoalWatch || d.ChangeOnly || d.EnableCode || d.Routine != nil || len(d.ConnectorIDs)+len(d.WebOrigins)+len(d.Contract.Artifacts) != 0 {
			return errors.New("a web page watch requires recurring inspect-only checks, one page, and an alert condition")
		}
	}
	expectedWatchSchedule := "* * * * *"
	if len(d.WatchSources) > 0 {
		expectedWatchSchedule = "*/5 * * * *"
	}
	if d.PollMinutes != 0 {
		var err error
		expectedWatchSchedule, err = WatchSchedule(d.PollMinutes)
		if err != nil {
			return err
		}
	}
	if d.MaxChecksPerDay < 0 || d.MaxChecksPerDay > 1440 || len(d.AlertWhen) > 2048 || strings.ContainsRune(d.AlertWhen, 0) {
		return errors.New("invalid watch notification conditions or daily limit")
	}
	if d.GoalWatch && (d.GoalID == "" || !d.ChangeOnly || d.Missed != "run_once" || d.EnableCode || len(d.WebOrigins) != 0 || d.Schedule != expectedWatchSchedule) {
		return errors.New("goal watches require a local goal, bounded polling, run_once catch-up, and no code delegation")
	}
	if len(d.WatchSources) > 4 || len(d.WatchSources) > 0 && !d.GoalWatch {
		return errors.New("watch sources require a goal watch with at most four sources")
	}
	seenWatch := make(map[string]bool)
	seenConnector := make(map[string]bool)
	for _, connectorID := range d.ConnectorIDs {
		if seenConnector[connectorID] {
			return errors.New("job connector is selected more than once")
		}
		seenConnector[connectorID] = true
	}
	for _, source := range d.WatchSources {
		key := source.ConnectorID + "/" + source.Operation
		if invalidID(source.ConnectorID) || seenWatch[key] || !seenConnector[source.ConnectorID] {
			return errors.New("watch source must use one selected connector operation")
		}
		seenWatch[key] = true
		switch source.Operation {
		case "fetch":
			if source.Query != "" || source.Days != 0 || source.CalendarID != "" {
				return errors.New("JSON watch accepts no query or calendar window")
			}
		case "gmail_list":
			if strings.TrimSpace(source.Query) == "" || len(source.Query) > 4096 || !utf8.ValidString(source.Query) || strings.ContainsRune(source.Query, 0) || source.Days != 0 || source.CalendarID != "" {
				return errors.New("Gmail watch requires a bounded search query")
			}
		case "calendar_events":
			if source.Query != "" || source.Days < 1 || source.Days > 30 {
				return errors.New("Calendar watch requires a 1-30 day window")
			}
		default:
			return errors.New("unsupported goal watch operation")
		}
	}
	if len(d.WatchSources) > 0 {
		for _, id := range d.ConnectorIDs {
			used := false
			for _, source := range d.WatchSources {
				if source.ConnectorID == id {
					used = true
				}
			}
			if !used {
				return errors.New("connected goal watch has an unscoped connector")
			}
		}
	}
	for _, connectorID := range d.ConnectorIDs {
		if invalidID(connectorID) {
			return errors.New("job connector identity is invalid")
		}
	}
	for connectorID, pin := range d.CredentialPins {
		decoded, err := hex.DecodeString(pin)
		if !seenConnector[connectorID] || err != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != pin {
			return errors.New("job credential pin is invalid")
		}
	}
	for connectorID, pin := range d.OAuthRefreshPins {
		if !seenConnector[connectorID] || len(pin) != sha256.Size*2 {
			return errors.New("job OAuth credential pin is invalid")
		}
		decoded, err := hex.DecodeString(pin)
		if err != nil || hex.EncodeToString(decoded) != pin {
			return errors.New("job OAuth credential pin is invalid")
		}
	}
	for connectorID, pin := range d.OAuthAccountPins {
		if !seenConnector[connectorID] || d.OAuthRefreshPins[connectorID] != "" || len(pin) != sha256.Size*2 {
			return errors.New("job OAuth account pin is invalid")
		}
		decoded, err := hex.DecodeString(pin)
		if err != nil || hex.EncodeToString(decoded) != pin {
			return errors.New("job OAuth account pin is invalid")
		}
	}
	if _, err := Schedule(d); err != nil {
		return err
	}
	return nil
}

// WatchSchedule keeps reviewed polling intervals separate from action authority.
func WatchSchedule(minutes int) (string, error) {
	switch minutes {
	case 5, 15, 30:
		return fmt.Sprintf("*/%d * * * *", minutes), nil
	case 60:
		return "0 * * * *", nil
	default:
		return "", errors.New("check frequency must be 5, 15, 30, or 60 minutes")
	}
}

// Digest binds an execution to the exact normalized definition loaded by the
// supervisor. Definitions contain identities and policy, but never secrets.
func (d Definition) Digest() (string, error) {
	if err := d.Validate(); err != nil {
		return "", err
	}
	payload, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

// PolicyDigest excludes scheduler bookkeeping so a running poll does not make
// an otherwise unchanged review stale. Source, authority, and budget edits do.
func (d Definition) PolicyDigest() (string, error) {
	d.UpdatedAt, d.LastScheduledAt = time.Time{}, time.Time{}
	payload, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

// CheckPolicyDigest identifies the settings under which evidence was checked.
// Pausing does not invalidate a successful observation. Keep PolicyDigest for
// reviewed edits: a concurrent pause must still make their review stale.
// Normalizing to enabled preserves digests of existing scheduled attempts.
func (d Definition) CheckPolicyDigest() (string, error) {
	d.Enabled = true
	return d.PolicyDigest()
}

func (s Store) Load(id string) (Definition, error) {
	if invalidID(id) {
		return Definition{}, errors.New("invalid job ID")
	}
	var definition Definition
	if err := readJSON(filepath.Join(s.root, "definitions", id+".json"), &definition); err != nil {
		return Definition{}, err
	}
	if definition.ID != id {
		return Definition{}, errors.New("job file identity does not match")
	}
	return definition, definition.Validate()
}

func (s Store) List() ([]Definition, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, "definitions"))
	if err != nil {
		return nil, err
	}
	var definitions []Definition
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		definition, err := s.Load(strings.TrimSuffix(entry.Name(), ".json"))
		if err != nil {
			return nil, err
		}
		definitions = append(definitions, definition)
	}
	sort.Slice(definitions, func(i, j int) bool { return definitions[i].Name < definitions[j].Name })
	return definitions, nil
}

func (s Store) SetEnabled(id string, enabled bool) (Definition, error) {
	return s.setEnabledReviewed(id, enabled, "")
}

// SetEnabledReviewed binds a UI pause/resume to the exact displayed agreement.
func (s Store) SetEnabledReviewed(id string, enabled bool, expected string) (Definition, error) {
	if expected == "" {
		return Definition{}, errors.New("review the current check before changing it")
	}
	return s.setEnabledReviewed(id, enabled, expected)
}

func (s Store) setEnabledReviewed(id string, enabled bool, expected string) (Definition, error) {
	unlock, err := s.lockDefinitions()
	if err != nil {
		return Definition{}, err
	}
	defer unlock()
	definition, err := s.Load(id)
	if err != nil {
		return Definition{}, err
	}
	if expected != "" {
		digest, err := definition.PolicyDigest()
		if err != nil || digest != expected {
			return Definition{}, errors.New("this check changed; refresh and review it again")
		}
	}
	if enabled && definition.Expired(time.Now()) {
		return Definition{}, errors.New("this check has ended; review a new end date before resuming")
	}
	definition.Enabled = enabled
	return s.save(definition)
}

func (s Store) Claim(id string, scheduled time.Time) (Definition, bool, error) {
	unlock, err := s.lockDefinitions()
	if err != nil {
		return Definition{}, false, err
	}
	defer unlock()
	definition, err := s.Load(id)
	if err != nil {
		return Definition{}, false, err
	}
	scheduled = scheduled.UTC().Truncate(time.Minute)
	if !definition.Enabled || definition.BeforeStart(time.Now()) || definition.BeforeStart(scheduled) || definition.Expired(time.Now()) || definition.Expired(scheduled) || !definition.RunAt.IsZero() && !definition.RunAt.Equal(scheduled) {
		return definition, false, nil
	}
	if !definition.LastScheduledAt.IsZero() && !definition.LastScheduledAt.Before(scheduled) {
		return definition, false, nil
	}
	definition.LastScheduledAt = scheduled
	definition, err = s.save(definition)
	return definition, err == nil, err
}

func (s Store) Remove(id string) error {
	return s.removeReviewed(id, "")
}

func (s Store) RemoveReviewed(id, expected string) error {
	if expected == "" {
		return errors.New("inspect the exact schedule before canceling it")
	}
	return s.removeReviewed(id, expected)
}
func (s Store) removeReviewed(id, expected string) error {
	unlock, err := s.lockDefinitions()
	if err != nil {
		return err
	}
	defer unlock()
	if expected != "" {
		definition, err := s.Load(id)
		if err != nil {
			return err
		}
		digest, err := definition.PolicyDigest()
		if err != nil {
			return err
		}
		if digest != expected {
			return errors.New("this schedule changed; inspect it again before canceling")
		}
	}
	if _, err := s.Load(id); err != nil {
		return err
	}
	return os.Remove(filepath.Join(s.root, "definitions", id+".json"))
}

// Begin persists immutable intent and lifecycle records before model work
// starts. The returned attempt must be completed with Record.
func (s Store) Begin(definition Definition, scheduledAt time.Time) (Attempt, error) {
	if definition.Expired(time.Now()) {
		return Attempt{}, errors.New("this check reached its reviewed end date")
	}
	digest, err := definition.Digest()
	if err != nil {
		return Attempt{}, err
	}
	now := time.Now().UTC()
	attempt := Attempt{
		InputEvents:      definition.RuntimeEvents,
		Version:          Version,
		ID:               newID("attempt"),
		JobID:            definition.ID,
		DefinitionSHA256: digest,
		ScheduledAt:      scheduledAt.UTC(),
		StartedAt:        now,
		Try:              1,
		Status:           "running",
	}
	jobDirectory := filepath.Join(s.root, "history", definition.ID)
	if err := os.MkdirAll(jobDirectory, 0o700); err != nil {
		return Attempt{}, err
	}
	directory := filepath.Join(jobDirectory, attempt.ID)
	if err := os.Mkdir(directory, 0o700); err != nil {
		return Attempt{}, err
	}
	intentRecord := intent{InputEvents: definition.RuntimeEvents, Version: Version, ExecutionID: attempt.ID, DefinitionSHA256: digest, ScheduledAt: attempt.ScheduledAt, StartedAt: attempt.StartedAt, Definition: definition}
	if err := writeJSONExclusive(filepath.Join(directory, "intent.json"), intentRecord); err != nil {
		return Attempt{}, err
	}
	events := []lifecycleEvent{{Version: Version, Status: "queued", At: now}, {Version: Version, Status: "running", At: now, Try: 1}}
	if err := writeEventsExclusive(filepath.Join(directory, "events.jsonl"), events); err != nil {
		return Attempt{}, err
	}
	return attempt, nil
}

// Record publishes the terminal result once and appends its terminal lifecycle
// event. An existing result is never overwritten.
func (s Store) Record(attempt Attempt) error {
	if invalidID(attempt.ID) || invalidID(attempt.JobID) || len(attempt.DefinitionSHA256) != sha256.Size*2 || attempt.StartedAt.IsZero() || attempt.FinishedAt.Before(attempt.StartedAt) || attempt.Try < 1 || strings.TrimSpace(attempt.Status) == "" || attempt.Status == "running" {
		return errors.New("job attempt is invalid")
	}
	if len(attempt.WatchCursors) > 4 {
		return errors.New("job watch has too many provider cursors")
	}
	seenCursors := make(map[string]bool)
	for _, cursor := range attempt.WatchCursors {
		connectorID, operation, found := strings.Cut(cursor.Source, "/")
		if !found || invalidID(connectorID) || operation != "gmail_list" || seenCursors[cursor.Source] || cursor.FullSyncAt.IsZero() || len(cursor.HistoryID) == 0 || len(cursor.HistoryID) > 32 || len(cursor.ScopeSHA256) != sha256.Size*2 {
			return errors.New("job watch provider cursor is invalid")
		}
		decoded, err := hex.DecodeString(cursor.ScopeSHA256)
		if err != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != cursor.ScopeSHA256 {
			return errors.New("job watch provider cursor scope is invalid")
		}
		for _, digit := range cursor.HistoryID {
			if digit < '0' || digit > '9' {
				return errors.New("job watch provider cursor is invalid")
			}
		}
		seenCursors[cursor.Source] = true
	}
	directory := filepath.Join(s.root, "history", attempt.JobID, attempt.ID)
	if info, err := os.Lstat(directory); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("job attempt intent is missing")
	}
	if err := writeJSONExclusive(filepath.Join(directory, "result.json"), attempt); err != nil {
		return err
	}
	return appendEvent(filepath.Join(directory, "events.jsonl"), lifecycleEvent{Version: Version, Status: attempt.Status, At: attempt.FinishedAt, Try: attempt.Try, Error: attempt.Error})
}

func (s Store) History(id string, limit int) ([]Attempt, error) {
	if invalidID(id) {
		return nil, errors.New("invalid job ID")
	}
	entries, err := os.ReadDir(filepath.Join(s.root, "history", id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var attempts []Attempt
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var attempt Attempt
		path := filepath.Join(s.root, "history", id, entry.Name())
		if entry.IsDir() {
			path = filepath.Join(path, "result.json")
		}
		err := readJSON(path, &attempt)
		if err == nil {
			attempts = append(attempts, attempt)
			continue
		}
		if entry.IsDir() && errors.Is(err, os.ErrNotExist) {
			var started intent
			if err := readJSON(filepath.Join(s.root, "history", id, entry.Name(), "intent.json"), &started); err != nil {
				return nil, err
			}
			recovered := Attempt{InputEvents: started.InputEvents, Version: Version, ID: started.ExecutionID, JobID: id, DefinitionSHA256: started.DefinitionSHA256, ScheduledAt: started.ScheduledAt, StartedAt: started.StartedAt, Try: 1, Status: "running"}
			for try := 1; try <= 3; try++ {
				var run RunReference
				readErr := readJSON(filepath.Join(s.root, "history", id, entry.Name(), fmt.Sprintf("try-%d.json", try)), &run)
				if errors.Is(readErr, os.ErrNotExist) {
					continue
				}
				if readErr != nil {
					return nil, readErr
				}
				recovered.Runs = append(recovered.Runs, run)
				recovered.Try = try
			}
			attempts = append(attempts, recovered)
			continue
		}
		return nil, fmt.Errorf("read job attempt %s: %w", entry.Name(), err)
	}
	sort.Slice(attempts, func(i, j int) bool { return attempts[i].StartedAt.After(attempts[j].StartedAt) })
	if limit > 0 && len(attempts) > limit {
		attempts = attempts[:limit]
	}
	return attempts, nil
}

func Schedule(definition Definition) (cron.Schedule, error) {
	if definition.Trigger != nil {
		if definition.Schedule != "" || !definition.RunAt.IsZero() || definition.GoalWatch {
			return nil, errors.New("event tasks cannot also have a timer or goal-watch rule")
		}
		if err := definition.Trigger.Validate(); err != nil {
			return nil, err
		}
		return eventSchedule{}, nil
	}
	if !definition.RunAt.IsZero() {
		if definition.Schedule != "" || !definition.RunAt.Equal(definition.RunAt.Truncate(time.Minute)) || definition.GoalWatch {
			return nil, errors.New("one-time tasks need one minute-precision time and no recurring rule")
		}
		if _, err := time.LoadLocation(definition.Timezone); err != nil {
			return nil, err
		}
		return boundedSchedule{Schedule: oneTimeSchedule{definition.RunAt}, Start: definition.StartsAt, End: definition.EndsAt}, nil
	}
	location, err := time.LoadLocation(definition.Timezone)
	if err != nil {
		return nil, fmt.Errorf("load job timezone: %w", err)
	}
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	schedule, err := parser.Parse(definition.Schedule)
	if err != nil {
		return nil, fmt.Errorf("parse five-field job schedule: %w", err)
	}
	return boundedSchedule{Schedule: locatedSchedule{Schedule: schedule, Location: location}, Start: definition.StartsAt, End: definition.EndsAt}, nil
}

type boundedSchedule struct {
	cron.Schedule
	Start, End time.Time
}

func (s boundedSchedule) Next(after time.Time) time.Time {
	if !s.Start.IsZero() && after.Before(s.Start) {
		after = s.Start.Add(-time.Nanosecond)
	}
	next := s.Schedule.Next(after)
	if !s.End.IsZero() && !next.IsZero() && !next.Before(s.End) {
		return time.Time{}
	}
	return next
}

type oneTimeSchedule struct{ At time.Time }

func (s oneTimeSchedule) Next(after time.Time) time.Time {
	if after.Before(s.At) {
		return s.At
	}
	return time.Time{}
}

type locatedSchedule struct {
	cron.Schedule
	Location *time.Location
}

func (s locatedSchedule) Next(after time.Time) time.Time {
	return s.Schedule.Next(after.In(s.Location)).In(after.Location())
}

func Due(definition Definition, now time.Time) (time.Time, bool, error) {
	if !definition.Enabled || definition.BeforeStart(now) || definition.Expired(now) {
		return time.Time{}, false, nil
	}
	schedule, err := Schedule(definition)
	if err != nil {
		return time.Time{}, false, err
	}
	minute := now.Truncate(time.Minute)
	if !definition.RunAt.IsZero() {
		at := definition.RunAt
		ready := !at.After(minute) && (definition.LastScheduledAt.IsZero() || definition.LastScheduledAt.Before(at)) && (definition.Missed == "run_once" || at.Equal(minute))
		return at, ready, nil
	}
	currentDue := schedule.Next(minute.Add(-time.Minute)).Equal(minute)
	if currentDue && (definition.LastScheduledAt.IsZero() || definition.LastScheduledAt.Before(minute)) {
		return minute, true, nil
	}
	if definition.Missed == "run_once" {
		anchor := definition.LastScheduledAt
		if anchor.IsZero() {
			anchor = definition.CreatedAt
		}
		next := latestDue(schedule, anchor, minute)
		if !next.IsZero() && !next.After(minute) {
			return next, true, nil
		}
	}
	return time.Time{}, false, nil
}

// Find the last missed slot in logarithmic time, coalescing downtime into one
// catch-up rather than replaying an old slot on each supervisor tick.
func latestDue(schedule cron.Schedule, anchor, now time.Time) time.Time {
	first := schedule.Next(anchor)
	if first.IsZero() || first.After(now) {
		return time.Time{}
	}
	low, high := anchor.Unix()/60, now.Unix()/60
	result := first
	for low <= high {
		mid := low + (high-low)/2
		next := schedule.Next(time.Unix(mid*60, 0))
		if !next.IsZero() && !next.After(now) {
			result = next
			low = mid + 1
		} else {
			high = mid - 1
		}
	}
	return result
}

// Expiry prevents new checks and retries. An already executing check may finish.
func (d Definition) Expired(now time.Time) bool {
	return !d.EndsAt.IsZero() && !now.Before(d.EndsAt)
}

func (d Definition) BeforeStart(now time.Time) bool {
	return !d.StartsAt.IsZero() && now.Before(d.StartsAt)
}

func newID(prefix string) string {
	value := make([]byte, 8)
	_, _ = rand.Read(value)
	return prefix + "-" + time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(value)
}

func invalidID(id string) bool {
	return id == "" || len(id) > 128 || strings.ContainsAny(id, "/\\\x00\r\n")
}

func readJSON(path string, target any) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("state file is not a regular file")
	}
	payload, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func writeJSON(path string, value any) error {
	payload, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".job-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(append(payload, '\n')); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

func writeJSONExclusive(path string, value any) error {
	payload, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(payload, '\n')); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

func writeEventsExclusive(path string, events []lifecycleEvent) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	for _, event := range events {
		if err := encoder.Encode(event); err != nil {
			_ = file.Close()
			return err
		}
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

func appendEvent(path string, event lifecycleEvent) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(file).Encode(event)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return privatefs.SyncDir(directory)
}

// ClaimBegin retains intent before moving the schedule watermark. The foreground
// supervisor holds the store's single-owner lock. A recovered intent claims its slot.
func (s Store) ClaimBegin(id string, scheduled time.Time) (Definition, Attempt, bool, error) {
	unlock, err := s.lockDefinitions()
	if err != nil {
		return Definition{}, Attempt{}, false, err
	}
	defer unlock()
	definition, err := s.Load(id)
	if err != nil {
		return Definition{}, Attempt{}, false, err
	}
	scheduled = scheduled.UTC().Truncate(time.Minute)
	if !definition.Enabled || definition.BeforeStart(time.Now()) || definition.BeforeStart(scheduled) || definition.Expired(time.Now()) || definition.Expired(scheduled) || !definition.RunAt.IsZero() && !definition.RunAt.Equal(scheduled) {
		return definition, Attempt{}, false, nil
	}
	if !definition.LastScheduledAt.Before(scheduled) {
		return definition, Attempt{}, false, nil
	}
	history, err := s.History(id, 0)
	if err != nil {
		return definition, Attempt{}, false, err
	}
	if definition.AccountTriggerFinished(history) {
		return definition, Attempt{}, false, nil
	}
	for _, attempt := range history {
		if attempt.ScheduledAt.Equal(scheduled) {
			definition.LastScheduledAt = scheduled
			_, err = s.save(definition)
			return definition, attempt, false, err
		}
	}
	if definition.Trigger != nil {
		definition.RuntimeEvents, err = s.PendingEvents(definition)
		if err != nil || len(definition.RuntimeEvents) == 0 {
			return definition, Attempt{}, false, err
		}
		if len(definition.RuntimeEvents) > 8 {
			definition.RuntimeEvents = definition.RuntimeEvents[:8]
		}
	}
	attempt, err := s.Begin(definition, scheduled)
	if err != nil {
		return definition, attempt, false, err
	}
	definition.LastScheduledAt = scheduled
	definition, err = s.save(definition)
	return definition, attempt, err == nil, err
}

// RunsAgain reports whether a run the app closed on gets one more try. Only
// runs that read or draft qualify: a second one cannot repeat a change. An
// account trigger looks at its account again by itself.
func (s Store) RunsAgain(definition Definition, cut Attempt, now time.Time) (bool, error) {
	if cut.Status != "interrupted" || !definition.Enabled || definition.Expired(now) || definition.EnableCode || definition.AccountTrigger != nil ||
		definition.Mode == action.Act || definition.Contract.ExternalActions == action.Approve || now.Sub(cut.ScheduledAt) > 24*time.Hour {
		return false, nil
	}
	history, err := s.History(definition.ID, 0)
	if err != nil {
		return false, err
	}
	for _, attempt := range history {
		if attempt.ID != cut.ID && !attempt.ScheduledAt.Before(cut.ScheduledAt) {
			return false, nil // tried twice, or a later run replaced it
		}
	}
	return true, nil
}

// CutOff lists the runs to start again after the app closed on them.
func (s Store) CutOff(now time.Time) ([]Attempt, error) {
	definitions, err := s.List()
	if err != nil {
		return nil, err
	}
	var cut []Attempt
	for _, definition := range definitions {
		if _, due, err := Due(definition, now); err != nil || due {
			continue // a newer run is about to start anyway
		}
		history, err := s.History(definition.ID, 0)
		if err != nil {
			return nil, err
		}
		for _, attempt := range history {
			again, err := s.RunsAgain(definition, attempt, now)
			if err != nil {
				return nil, err
			}
			if again {
				cut = append(cut, attempt)
				break
			}
		}
	}
	return cut, nil
}

// BeginAgain starts one more attempt for a run CutOff returned.
func (s Store) BeginAgain(cut Attempt) (Definition, Attempt, error) {
	unlock, err := s.lockDefinitions()
	if err != nil {
		return Definition{}, Attempt{}, err
	}
	defer unlock()
	definition, err := s.Load(cut.JobID)
	if err != nil {
		return Definition{}, Attempt{}, err
	}
	if again, err := s.RunsAgain(definition, cut, time.Now()); err != nil || !again {
		return Definition{}, Attempt{}, errors.Join(errors.New("this check no longer needs a second run"), err)
	}
	definition.RuntimeEvents = cut.InputEvents
	attempt, err := s.Begin(definition, cut.ScheduledAt)
	return definition, attempt, err
}

// Reconcile marks attempts owned by an interrupted supervisor without replaying effects.
func (s Store) Reconcile() ([]Attempt, error) {
	definitions, err := s.List()
	if err != nil {
		return nil, err
	}
	var interrupted []Attempt
	for _, definition := range definitions {
		history, err := s.History(definition.ID, 0)
		if err != nil {
			return nil, err
		}
		for _, attempt := range history {
			if attempt.Status != "running" {
				continue
			}
			attempt.Status = "interrupted"
			attempt.Error = "previous supervisor stopped; inspect retained work before retry"
			attempt.FinishedAt = time.Now().UTC()
			if err := s.Record(attempt); err != nil {
				return nil, err
			}
			interrupted = append(interrupted, attempt)
		}
	}
	return interrupted, nil
}
