package continuity

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/goal"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/memory"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

func terms(query string) []string {
	var result []string
	stop := " a an the what when where who why how was were is are am i me my you your we our it its this that these those do did does about please remember recall tell said earlier before again and or to of in for with from can could would should have has had "
	for _, word := range strings.FieldsFunc(strings.ToLower(query), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) }) {
		if strings.Contains(stop, " "+word+" ") || len([]rune(word)) < 2 {
			continue
		}
		result = append(result, word)
		if len(result) == 24 {
			break
		}
	}
	return result
}

func recall(ctx context.Context, stateDir string, sessions worksession.Store, memories memory.Store, model agent.Model, options Options, completeRecent map[string]bool, notices *[]string) ([]Recall, error) {
	budget := budgetFor(model, options.Query, options.ReservedTokens)
	remaining := budget.recall
	words := terms(options.Query)
	if len(words) == 0 {
		return nil, nil
	}
	goals, err := goal.Open(stateDir)
	if err != nil {
		return nil, err
	}
	records, err := goals.List()
	if err != nil {
		return nil, err
	}
	denied := map[string]bool{}
	for _, g := range records {
		if g.ID != options.GoalID && g.ConversationID != "" {
			denied[g.ConversationID] = true
		}
	}
	candidates, err := sessions.SearchHistory(ctx, words, 64)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		*notices = append(*notices, "Indexed archive recall is unavailable; this reply uses recent messages and current memory.")
		return nil, nil
	}
	// Eligibility is also checked BEFORE embedding, so disallowed source text
	// cannot be sent to a local or cloud embedding endpoint.
	eligibility := func(m worksession.HistoryMatch) (bool, error) {
		if m.Chat == options.ConversationID && completeRecent[m.Key] {
			return false, nil
		}
		if m.Chat != options.ConversationID && !options.ReferToChats || denied[m.Chat] {
			return false, nil
		}
		allowed, err := sessions.HistoryWithinScope(m.Chat, denied)
		if err != nil || !allowed {
			return false, nil
		}
		if m.Chat != options.ConversationID {
			blocked, err := memories.HistorySuppressed(m.Chat, options.GoalID)
			if err != nil {
				return false, err
			}
			if blocked {
				if err := sessions.DropHistoryVectors(ctx, m.Chat, ""); err != nil {
					return false, err
				}
				return false, nil
			}
		}
		q := worksession.HistoryQuery{Chat: m.Chat, At: options.BeforeTime}
		if m.Chat == options.ConversationID {
			q.Before = options.BeforeSequence
		}
		return sessions.HistoryMatchEligible(ctx, q, m)
	}
	if options.Embedder != nil {
		semantic, err := semanticHistory(ctx, sessions, memories, model, options, eligibility)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			*notices = append(*notices, "Semantic archive recall is unavailable; exact-word search remains active.")
		} else {
			candidates = fuseHistory(candidates, semantic)
			*notices = append(*notices, "Archive recall combines exact words and available semantic matches. Embeddings catch up in bounded pages; recall is selective, not exhaustive.")
		}
	}
	var result, batch []Recall
	seen := map[string]bool{}
	full := func() bool { return (len(result) == 4 && !budget.adaptive) || len(result) >= 16 }
	keep := func() error { // checks a few matches at once; each check can be a slow model call
		turns := make([]worksession.ContextTurn, len(batch))
		for i, item := range batch {
			turns[i] = item.Turn
			turns[i].ID = strconv.Itoa(i)
		}
		checked, err := screen(ctx, memories, model, options.GoalID, turns)
		if err != nil {
			return err
		}
		for _, turn := range checked {
			i, _ := strconv.Atoi(turn.ID)
			turn.ID = batch[i].Turn.ID
			item := Recall{batch[i].ConversationID, turn}
			if full() {
				break
			}
			if budget.adaptive {
				data, _ := json.Marshal(item)
				cost := budget.profile.Count(string(data))
				if cost > remaining {
					continue
				}
				remaining -= cost
			}
			result = append(result, item)
		}
		batch = batch[:0]
		return nil
	}
	for _, m := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		allowed, err := eligibility(m)
		if err != nil || !allowed {
			continue
		}
		t, err := sessions.ReadHistoryMatch(ctx, m)
		if err != nil {
			continue
		}
		key := m.Chat + ":" + m.Key
		if seen[key] {
			continue
		}
		seen[key] = true
		if batch = append(batch, Recall{m.Chat, t}); len(batch) < 8 {
			continue
		}
		if err := keep(); err != nil {
			return nil, err
		}
		if full() {
			return result, nil
		}
	}
	if err := keep(); err != nil {
		return nil, err
	}
	return result, nil
}

func commitments(stateDir string, options Options) ([]Commitment, error) {
	store, err := goal.Open(stateDir)
	if err != nil {
		return nil, err
	}
	records, err := store.List()
	if err != nil {
		return nil, err
	}
	var result []Commitment
	for _, record := range records {
		if record.Status != goal.Active || !options.Main && record.ID != options.GoalID {
			continue
		}
		plan, err := store.LoadPlan(record.ID)
		if err != nil {
			return nil, err
		}
		item := Commitment{GoalID: record.ID, Title: Clip(record.Title, 256), Context: Clip(record.Context, 768), PlanRevision: plan.Revision}
		for _, step := range plan.Steps {
			if step.Status != goal.StepDone {
				item.Steps = append(item.Steps, goal.Step{ID: step.ID, Title: Clip(step.Title, 256), Status: step.Status, DueAt: step.DueAt, StartsAt: step.StartsAt, EndsAt: step.EndsAt, DependsOn: step.DependsOn[:min(8, len(step.DependsOn))], UpdatedAt: step.UpdatedAt})
			}
			if len(item.Steps) == 4 {
				break
			}
		}
		result = append(result, item)
		if len(result) == 6 {
			break
		}
	}
	return result, nil
}

type Task struct {
	ConversationID  string `json:"conversation_id"`
	RequestID       string `json:"request_id"`
	Title           string `json:"title"`
	RecordedState   string `json:"recorded_state"`
	NeedsInspection bool   `json:"needs_inspection"`
}

func taskRecords(sessions worksession.Store, current string, turns []worksession.ContextTurn) ([]Task, []Report, error) {
	ids := []string{current}
	seen := map[string]bool{current: true}
	for i := len(turns) - 1; i >= 0 && len(ids) < 9; i-- {
		id := turns[i].TaskChat
		if id != "" && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	var result []Task
	type outcome struct {
		chat    string
		request worksession.Request
	}
	var outcomes []outcome
	titles := map[string]string{}
	for _, id := range ids {
		if origin, err := sessions.DialogueTask(id); err == nil && origin != nil {
			if chat, err := sessions.Load(id); err == nil && chat.Title != "New chat" {
				titles[id] = chat.Title
			}
		}
		journal, err := sessions.LoadRequests(id)
		if errors.Is(err, os.ErrNotExist) {
			result = append(result, Task{ConversationID: id, RecordedState: "owner_unavailable", NeedsInspection: true})
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		for _, r := range journal.Requests {
			title := r.Text
			if titles[id] != "" {
				title = titles[id]
			}
			if len(result) < 12 && (r.Pending() || r.AwaitingRecovery()) {
				result = append(result, Task{ConversationID: id, RequestID: r.ID, Title: Clip(title, 512), RecordedState: r.State, NeedsInspection: true})
			}
			if r.State == "completed" || r.State == "failed" || r.State == "stopped" {
				outcomes = append(outcomes, outcome{id, r})
			}
		}
	}
	sort.SliceStable(outcomes, func(i, j int) bool { return outcomes[i].request.UpdatedAt.After(outcomes[j].request.UpdatedAt) })
	var reports []Report
	for _, o := range outcomes[:min(4, len(outcomes))] {
		r := o.request
		title := r.Text
		if titles[o.chat] != "" {
			title = titles[o.chat]
		}
		report := Report{ID: r.ID, ConversationID: o.chat, Title: Clip(title, 256), State: r.State, UpdatedAt: r.UpdatedAt, Summary: "Retained output is unavailable; inspect the owning task before relying on an outcome."}
		if r.RevisionID != "" {
			revision, err := sessions.LoadRevision(o.chat, r.RevisionID)
			if err == nil {
				report.Summary = Clip(revision.FinalText, 2048)
			}
		}
		reports = append(reports, report)
	}
	return result, reports, nil
}

type Schedule struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Cron               string `json:"cron"`
	Timezone           string `json:"timezone"`
	RequiresOnlineHost bool   `json:"requires_online_host"`
}

func schedules(stateDir string, options Options) ([]Schedule, error) {
	store, err := jobs.Open(stateDir)
	if err != nil {
		return nil, err
	}
	definitions, err := store.List()
	if err != nil {
		return nil, err
	}
	var result []Schedule
	for _, d := range definitions {
		if !d.Enabled || !options.Main && (options.GoalID == "" || d.GoalID != options.GoalID) {
			continue
		}
		result = append(result, Schedule{d.ID, Clip(d.Name, 256), d.Schedule, d.Timezone, true})
		if len(result) == 6 {
			break
		}
	}
	return result, nil
}

func screenReferences(ctx context.Context, memories memory.Store, model agent.Model, scope string, result *Context) error {
	var checks []worksession.ContextTurn
	add := func(value any) error {
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if len(data) > 8*1024 {
			return errors.New("retained commitment exceeds its complete privacy-comparison bound")
		}
		checks = append(checks, worksession.ContextTurn{ID: strconv.Itoa(len(checks)), User: string(data)})
		return nil
	}
	if err := errors.Join(each(result.Commitments, add), each(result.Tasks, add), each(result.Schedules, add), each(result.Reports, add), each(result.Results, add)); err != nil {
		return err
	}
	safe, err := screen(ctx, memories, model, scope, checks)
	if err != nil {
		return err
	}
	allowed, next := map[string]bool{}, 0
	for _, check := range safe {
		allowed[check.ID] = true
	}
	withheld := func() bool { next++; return !allowed[strconv.Itoa(next-1)] } // asked in the order added
	result.Commitments = drop(result.Commitments, withheld)
	result.Tasks = drop(result.Tasks, withheld)
	result.Schedules = drop(result.Schedules, withheld)
	result.Reports = drop(result.Reports, withheld)
	result.Results = drop(result.Results, withheld)
	return nil
}

func each[T any](items []T, do func(any) error) error {
	for _, item := range items {
		if err := do(item); err != nil {
			return err
		}
	}
	return nil
}

func drop[T any](items []T, withheld func() bool) []T {
	return slices.DeleteFunc(items, func(T) bool { return withheld() })
}
