package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/lifecycle"
	"github.com/gongahkia/bag-of-noids/internal/uisnapshot"
	sharedusage "github.com/gongahkia/bag-of-noids/internal/usage"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
)

func dataControl(ctx context.Context, stateDir, action string, args []string) (workapp.ControlScreen, error) {
	s, err := lifecycle.Open(stateDir)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	notice := ""
	reset := false
	clearGoal := false
	var removedConversations []string
	var sourceMoves []workapp.SourceMove
	// "/data plan chats" opens straight at that deletion review (Settings).
	if action == "status" && len(args) == 2 && args[0] == "plan" && args[1] == "chats" {
		action, args = "plan", args[1:]
	}
	switch action {
	case "finish-restore-review":
		path := filepath.Join(stateDir, names.Data(stateDir), "data-control", "restore-reviewed.json")
		if err = os.WriteFile(path, []byte(time.Now().UTC().Format(time.RFC3339)), 0600); err != nil {
			return workapp.ControlScreen{}, err
		}
		usage, err := sharedusage.Open(stateDir)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		policy, err := usage.Policy()
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if policy.Paused {
			next := policy
			next.Paused = false
			if err = usage.SaveReviewedPolicy(next, policy); err != nil {
				return workapp.ControlScreen{}, err
			}
		}
		notice = "This copy is ready to chat. Scheduled runs stay off until you turn them on."
	case "relink-source":
		if len(args) != 1 {
			return workapp.ControlScreen{}, errors.New("choose a source folder to relink")
		}
		return workapp.ControlScreen{Panel: uisnapshot.Panel{Kind: "data", Title: "Relink a moved source folder", Blocks: []uisnapshot.Block{{Lines: []string{"Missing source: " + args[0], "Choose the corresponding existing project folder. The next screen reviews every metadata change; source files are never changed."}}}}, Actions: []workapp.ControlAction{{Key: "Enter", Label: "Choose the replacement folder", Action: "relink-plan", Fields: []workapp.ControlField{{Label: "Old source folder", Kind: "directory", Value: args[0]}, {Label: "Existing new source folder", Kind: "directory"}}, Review: true}}}, nil

	case "relink-plan":
		if len(args) != 2 {
			return workapp.ControlScreen{}, errors.New("choose the old and new source directories")
		}
		plan, err := s.PreviewRelink(ctx, args[0], args[1])
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		return relinkPlanScreen(plan), nil
	case "relink-apply":
		if len(args) != 1 {
			return workapp.ControlScreen{}, errors.New("review source mapping before applying it")
		}
		plan, err := s.LoadRelinkPlan(args[0])
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		count, err := s.Relink(ctx, args[0])
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		sourceMoves = []workapp.SourceMove{{From: plan.From, To: plan.To}}
		notice = fmt.Sprintf("Relinked %d metadata references. Affected checks are paused. Existing transcript and artifact bytes retain their original evidence.", count)

	case "restore-plan":
		if len(args) != 3 {
			return workapp.ControlScreen{}, errors.New("choose the archive, a new profile directory, and optional source mappings")
		}
		mappings, err := lifecycle.SourceMappings(strings.ReplaceAll(args[2], ";", "\n"))
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		plan, err := s.PreviewRestore(ctx, args[0], args[1], mappings)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		return restorePlanScreen(plan), nil
	case "restore-apply":
		if len(args) != 1 {
			return workapp.ControlScreen{}, errors.New("preview the restore before applying it")
		}
		if _, err := s.Restore(ctx, args[0]); err != nil {
			return workapp.ControlScreen{}, err
		}
		notice = "Restored. Nothing here has changed. Open the copy under Restored copies."

	case "backup", "verify":
		if len(args) != 1 {
			return workapp.ControlScreen{}, errors.New("choose one backup file path")
		}
		if action == "backup" {
			_, err := s.Export(ctx, args[0])
			if err != nil {
				return workapp.ControlScreen{}, err
			}
			notice = "Backed up to " + args[0] + ". Keep it private: the file isn’t locked."
		} else {
			m, err := lifecycle.VerifyBackup(ctx, args[0])
			if err != nil {
				return workapp.ControlScreen{}, err
			}
			notice = fmt.Sprintf("Verified %d files and their checksums. Backup created %s for state directory %s.", len(m.Files), m.CreatedAt.Format(time.RFC1123), m.StateDir)
		}
	case "retention":
		if len(args) != 4 {
			return workapp.ControlScreen{}, errors.New("provide history, saved knowledge, and snapshot retention days")
		}
		var days [3]int
		for i, arg := range args[1:] {
			days[i], err = strconv.Atoi(arg)
			if err != nil {
				return workapp.ControlScreen{}, err
			}
		}
		p := lifecycle.Policy{HistoryDays: days[0], KnowledgeDays: days[1], SnapshotDays: days[2]}
		var expected lifecycle.Policy
		if err = json.Unmarshal([]byte(args[0]), &expected); err != nil {
			return workapp.ControlScreen{}, err
		}
		if err = s.SaveReviewedPolicy(p, expected); err != nil {
			return workapp.ControlScreen{}, err
		}
		notice = "Retention saved. Automatic cleanup runs at startup and daily while the local supervisor is active. Preview cleanup to review the current eligible files."
	case "plan", "cleanup":
		var p lifecycle.Plan
		if action == "cleanup" {
			p, err = s.PreviewRetention(ctx, time.Now())
		} else {
			if len(args) != 1 {
				return workapp.ControlScreen{}, errors.New("choose a deletion scope")
			}
			p, err = s.PreviewDelete(ctx, args[0])
		}
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if p.Scope == "chats" {
			return deleteChatsScreen(p), nil
		}
		return dataPlanScreen(p), nil
	case "keep":
		if screen, err := keepScreen(ctx, s, args); err != nil || screen != nil {
			if screen == nil {
				screen = &workapp.ControlScreen{}
			}
			return *screen, err
		}
	case "apply":
		if len(args) != 1 {
			return workapp.ControlScreen{}, errors.New("preview data removal before applying it")
		}
		p, err := s.LoadPlan(args[0])
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		count, err := s.Apply(ctx, args[0])
		if errors.Is(err, lifecycle.ErrChanged) && p.Scope == "chats" {
			if p, err = s.PreviewDelete(ctx, p.Scope); err != nil {
				return workapp.ControlScreen{}, err
			}
			screen := deleteChatsScreen(p)
			screen.Panel.Notice = "Something new arrived while this page was open, so nothing was deleted. This is what would go now."
			return screen, nil
		}
		if err != nil {
			return workapp.ControlScreen{}, fmt.Errorf("removed %d files before stopping: %w; refresh and preview remaining data", count, err)
		}
		notice = fmt.Sprintf("Deleted %s. Your own files were not touched.", countLabel(count, "file"))
		reset = p.Scope == "all" || p.Scope == "history" || p.Scope == "chats"
		clearGoal = p.Scope == "all"
		if p.Scope == "retention" {
			seen := map[string]bool{}
			for _, item := range p.Items {
				parts := strings.Split(filepath.ToSlash(item.Path), "/")
				if len(parts) > 1 && parts[0] == "conversations" && !seen[parts[1]] {
					removedConversations = append(removedConversations, parts[1])
					seen[parts[1]] = true
				}
			}
		}
	case "delete-options":
		return workapp.ControlScreen{Panel: uisnapshot.Panel{Kind: "data", Title: "Choose private content to delete", Blocks: []uisnapshot.Block{{Lines: []string{"Each choice opens a file-count and scope review. Nothing is removed until you confirm that review.", "Deleting a saved fact alone does not erase it from prior transcripts. All retained Work and knowledge includes those local historical copies.", "Original external project files, exports, credentials, provider settings, browser profiles, and shared usage counters remain."}}}}, Actions: []workapp.ControlAction{{Key: "K", Label: "Saved knowledge and retrieval cache", Action: "plan", Args: []string{"knowledge"}}, {Key: "H", Label: "Work history, transcripts, and excerpts", Action: "plan", Args: []string{"history"}}, {Key: "C", Label: "All chats and memory", Action: "plan", Args: []string{"chats"}}, {Key: "S", Label: "Unused source snapshots", Action: "plan", Args: []string{"snapshots"}}, {Key: "A", Label: "All retained Work and knowledge", Action: "plan", Args: []string{"all"}}}}, nil
	}
	view, err := s.Inventory(ctx)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	var total int64
	for _, group := range view.Groups {
		total += group.Bytes
	}
	screen := workapp.ControlScreen{SourceMoves: sourceMoves, ResetConversation: reset, ClearGoal: clearGoal, RemovedConversations: removedConversations,
		Panel: uisnapshot.Panel{Kind: "data", Title: "Data & backups", Notice: notice, Summary: []uisnapshot.Field{{Label: "Storage used", Value: byteLabel(total)}}}}
	home, err := os.UserHomeDir()
	if err != nil {
		return screen, err
	}
	destination := filepath.Join(home, "bag-of-noids-private-backup-"+time.Now().Format("20060102-150405")+".tar.gz")
	screen.Actions = []workapp.ControlAction{
		{Group: "Backups", Label: "Back up now", Action: "backup", Detail: "Saves your chats, memory and files as one file. Passwords are left out, and the file isn’t locked, so keep it private.", Fields: []workapp.ControlField{{Label: "Save as", Kind: "save", Value: destination, Help: "Keep it somewhere private, such as an external drive."}}, Save: true},
		{Group: "Backups", Label: "Restore a backup", Action: "restore-plan", Detail: "Opens as a separate copy, so nothing here is replaced.", Fields: []workapp.ControlField{{Label: "Backup file", Kind: "file"}, {Label: "Folder for the restored copy", Kind: "save", Value: filepath.Join(home, "bag-of-noids-restored-"+time.Now().Format("20060102-150405"))}, {Label: "Moved folders (optional)", Kind: "text", Help: "Only if a folder it used has moved: /old/folder=/new/folder; /old/two=/new/two"}}, Save: true},
	}
	copies, err := s.RestoredCopies()
	if err != nil {
		return screen, err
	}
	for _, c := range copies { // the page opens these itself (web/restored-copy.mjs)
		screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "Restored copies", Identity: c.Plan.Target, Label: "Open the copy from " + c.RestoredAt.Local().Format("2 Jan, 15:04"), Detail: c.Plan.Target, Action: "status"})
	}
	expected, err := json.Marshal(view.Policy)
	if err != nil {
		return screen, err
	}
	for _, keep := range keepKinds {
		days, shown := keep.days(&view.Policy), false
		screen.Panel.Summary = append(screen.Panel.Summary, uisnapshot.Field{Label: "Keep " + keep.plural, Value: keepLabel(*days)})
		for _, choice := range keepChoices {
			state := ""
			if choice == *days {
				state, shown = "chosen", true
			}
			screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "Keep", Identity: keep.id, Label: keep.label + ": " + keepLabel(choice), State: state, Action: "keep", Args: []string{string(expected), keep.id, strconv.Itoa(choice)}})
		}
		if !shown { // set in chat to a length the menu does not offer
			screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "Keep", Identity: keep.id, Label: keep.label + ": " + keepLabel(*days), State: "chosen", Action: "status"})
		}
	}
	if data, readErr := os.ReadFile(filepath.Join(view.StateDir, names.Data(view.StateDir), "data-control", "restored.json")); readErr == nil {
		var restored lifecycle.RestoreReceipt
		if err = json.Unmarshal(data, &restored); err != nil {
			return workapp.ControlScreen{}, err
		}
		sources, err := s.SourceFolders(ctx)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		for _, source := range sources {
			if info, err := os.Stat(source.Destination); err != nil || !info.IsDir() {
				screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "Missing folders", Label: source.Destination, Detail: "This folder isn’t on this computer. Choose where it is now.", Action: "relink-plan", Fields: relinkFields(source.Destination)})
			}
		}
		if _, err := os.Stat(filepath.Join(view.StateDir, names.Data(view.StateDir), "data-control", "restore-reviewed.json")); errors.Is(err, os.ErrNotExist) {
			screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "This restored copy", Label: "Start using this copy", Detail: "New messages are paused until you do. Scheduled runs stay off until you turn them on.", Action: "finish-restore-review"})
		}
	}
	screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "On this computer", Label: "Delete chats and memory", Action: "plan", Args: []string{"chats"}})
	return screen, nil
}

func relinkFields(from string) []workapp.ControlField {
	return []workapp.ControlField{{Label: "Folder that moved", Kind: "directory", Value: from}, {Label: "Where it is now", Kind: "directory"}}
}

// What Settings → Data & backups can keep for a set time, and for how long.
var keepKinds = []struct {
	id, label, plural string
	days              func(*lifecycle.Policy) *int
}{
	{"history", "Chats and finished tasks", "chats and finished tasks", func(p *lifecycle.Policy) *int { return &p.HistoryDays }},
	{"knowledge", "Memories", "memories", func(p *lifecycle.Policy) *int { return &p.KnowledgeDays }},
	{"snapshots", "Old copies of your files", "old copies of your files", func(p *lifecycle.Policy) *int { return &p.SnapshotDays }},
}
var keepChoices = []int{0, 365, 90, 30}

func keepLabel(days int) string {
	switch days {
	case 0:
		return "Until I delete them"
	case 365:
		return "1 year"
	}
	return strconv.Itoa(days) + " days"
}

// keepScreen saves a longer time at once. A shorter one deletes things, so it
// first says how much would go.
func keepScreen(ctx context.Context, s lifecycle.Store, args []string) (*workapp.ControlScreen, error) {
	if len(args) < 3 || len(args) > 4 {
		return nil, errors.New("open Data & backups again before changing it")
	}
	var expected lifecycle.Policy
	if err := json.Unmarshal([]byte(args[0]), &expected); err != nil {
		return nil, err
	}
	days, err := strconv.Atoi(args[2])
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(keepKinds, func(k struct {
		id, label, plural string
		days              func(*lifecycle.Policy) *int
	}) bool {
		return k.id == args[1]
	})
	if at < 0 {
		return nil, errors.New("choose what to keep")
	}
	next := expected
	before := *keepKinds[at].days(&next)
	*keepKinds[at].days(&next) = days
	if days > 0 && (before == 0 || days < before) && len(args) == 3 {
		plan, err := s.PreviewPolicy(ctx, time.Now(), next)
		if err != nil {
			return nil, err
		}
		if plan.Files > 0 {
			return &workapp.ControlScreen{Panel: uisnapshot.Panel{Kind: "keep-review", Title: "Keep for " + keepLabel(days), Blocks: []uisnapshot.Block{{Lines: []string{
				fmt.Sprintf("From now on, %s older than %s are deleted for good.", keepKinds[at].plural, keepLabel(days)),
				fmt.Sprintf("%s (%s) would go today. Anything an ongoing goal or scheduled run still needs is kept.", countLabel(plan.Files, "file"), byteLabel(plan.Bytes))}}}},
				Actions: []workapp.ControlAction{{Key: "Enter", Label: "Delete after " + keepLabel(days), Action: "keep", Args: append(slices.Clone(args), "reviewed")}}}, nil
		}
	}
	return nil, s.SaveReviewedPolicy(next, expected)
}
func countLabel(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(count) + " " + noun + "s"
}

// deleteChatsScreen says in plain words what "Delete chats and memory" removes.
func deleteChatsScreen(p lifecycle.Plan) workapp.ControlScreen {
	chats, memories := map[string]bool{}, 0
	for _, item := range p.Items {
		parts := strings.Split(filepath.ToSlash(item.Path), "/")
		if len(parts) > 2 && parts[0] == "conversations" {
			chats[parts[1]] = true
		}
		// one file each at the top; the rest are locks and written-out copies
		if !item.Directory && len(parts) == 2 && !strings.HasPrefix(parts[1], ".") && (parts[0] == "memory" || parts[0] == "knowledge" || parts[0] == "learnings") {
			memories++
		}
	}
	screen := workapp.ControlScreen{Panel: uisnapshot.Panel{Kind: "delete-chats", Title: "Delete chats and memory", Blocks: []uisnapshot.Block{
		{Title: "Goes", Lines: []string{countLabel(len(chats), "chat") + ", with all attachments and results", strings.Replace(countLabel(memories, "memory or skill"), "memory or skills", "memories and skills", 1)}}}}}
	if len(p.Items) > 0 {
		screen.Actions = []workapp.ControlAction{{Key: "Enter", Label: "Delete chats and memory", Action: "apply", Args: []string{p.ID}}}
	}
	return screen
}
func dataPlanScreen(p lifecycle.Plan) workapp.ControlScreen {
	lines := []string{"Scope: " + p.Scope, fmt.Sprintf("Selected: %d files · %d folders · %s", p.Files, p.Folders, byteLabel(p.Bytes)), "Review ID: " + p.ID, "This review expires after one hour and is rejected if selected data changes."}
	lines = append(lines, p.Notes...)
	var paths []string
	for _, item := range p.Items {
		if !item.Directory {
			paths = append(paths, item.Path)
			if len(paths) == 20 {
				break
			}
		}
	}
	if len(paths) == 0 {
		paths = []string{"No files are eligible."}
	} else if p.Files > len(paths) {
		paths = append(paths, fmt.Sprintf("… %d more files; the saved review contains the complete list", p.Files-len(paths)))
	}
	screen := workapp.ControlScreen{Panel: uisnapshot.Panel{Kind: "confirmation", Title: "Review private data removal", Blocks: []uisnapshot.Block{{Title: "Removal agreement", Lines: lines}, {Title: "Selected file examples", Lines: paths}}}}
	if len(p.Items) > 0 {
		screen.Actions = []workapp.ControlAction{{Key: "Enter", Label: fmt.Sprintf("Delete %d files and %d folders", p.Files, p.Folders), Action: "apply", Args: []string{p.ID}}}
	}
	return screen
}
func daysLabel(days int) string {
	if days == 0 {
		return "keep until deleted"
	}
	return strconv.Itoa(days) + " days"
}
func byteLabel(bytes int64) string {
	if bytes < 1024 {
		return strconv.FormatInt(bytes, 10) + " B"
	}
	if bytes < 1<<20 {
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1<<20))
}

func restorePlanScreen(p lifecycle.RestorePlan) workapp.ControlScreen {
	lines := []string{
		fmt.Sprintf("This backup is complete and undamaged: %s, %s.", countLabel(p.Files, "file"), byteLabel(p.Bytes)),
		"It goes into its own folder, " + p.Target + ". Your chats and memory here stay as they are.",
		"In the copy, scheduled runs stay off until you turn them on.",
		"Backups don’t hold passwords or sign-ins. Add those again in the copy.",
	}
	if p.InterruptedRuns > 0 {
		lines = append(lines, "Work that was unfinished when you backed up won’t carry on.")
	}
	blocks := []uisnapshot.Block{{Title: "What happens", Lines: lines}}
	var missing []string
	for _, source := range p.Sources {
		if !source.Available {
			missing = append(missing, source.Original)
		}
	}
	if len(missing) > 0 {
		blocks = append(blocks, uisnapshot.Block{Title: "Folders not found on this computer", Lines: append(missing, "To keep using one that moved, go back and add it under Moved folders.")})
	}
	return workapp.ControlScreen{Panel: uisnapshot.Panel{Kind: "confirmation", Title: "Restore this backup?", Blocks: blocks}, Actions: []workapp.ControlAction{{Key: "Enter", Label: "Restore", Action: "restore-apply", Args: []string{p.ID}}}}
}

func profileLaunch(root string) string {
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }
	return "BAG_OF_NOIDS_STATE_DIR=" + quote(root) + " BAG_OF_NOIDS_CONFIG_DIR=" + quote(filepath.Join(root, "config")) + " bag-of-noids"
}
func relinkPlanScreen(p lifecycle.RelinkPlan) workapp.ControlScreen {
	lines := []string{"From: " + p.From, "To: " + p.To, fmt.Sprintf("Update %d navigation metadata files. Affected checks will be paused.", len(p.Edits)), "Original projects, artifact bytes, transcript text, and evidence hashes remain unchanged.", "The review expires after one hour; changed references require a fresh preview.", "An interrupted update is rolled back from a private recovery journal before this profile is used again."}
	var paths []string
	for _, edit := range p.Edits {
		paths = append(paths, edit.Path)
	}
	return workapp.ControlScreen{Panel: uisnapshot.Panel{Kind: "confirmation", Title: "Review source folder relink", Blocks: []uisnapshot.Block{{Title: "Source mapping", Lines: lines}, {Title: "Affected metadata", Lines: paths}}}, Actions: []workapp.ControlAction{{Key: "Enter", Label: "Relink these reviewed source references", Action: "relink-apply", Args: []string{p.ID}}}}
}
