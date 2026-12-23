package workrun

import (
	"fmt"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/snapshot"
	"github.com/gongahkia/hot-cross-buns/internal/tools"
)

// refreshIfChanged takes a new copy of a chat's folder when the folder changed
// since the last copy. When it can't, the earlier copy stays in use and the
// notice says so, so an old reading is never passed off as current.
func refreshIfChanged(current snapshot.Manifest, stateDir string, options snapshot.Options, now func() time.Time) (snapshot.Manifest, string) {
	changed, err := snapshot.Changed(current, options)
	if err == nil && !changed {
		return snapshot.Manifest{}, ""
	}
	if err == nil {
		options.Now = now
		var fresh snapshot.Manifest
		if fresh, err = snapshot.Create(current.SourcePath, stateDir, options); err == nil {
			return fresh, ""
		}
	}
	return snapshot.Manifest{}, "\nThe source folder could not be read again, so source/ holds the copy from " + current.CreatedAt.UTC().Format(time.RFC3339) + ". It may be out of date; say so if the answer depends on it."
}

// Compare frozen bytes at the revision boundary. Only a scoped list_files
// result can reveal a path. A missing entry might now be excluded.
func describeSourceRefresh(previous, current snapshot.Manifest, surface []agent.Tool) string {
	if previous.ID == "" || current.ID == previous.ID {
		return ""
	}
	if previous.SourcePath != current.SourcePath {
		return "\nThe selected source folder has changed. Recheck relevant files in source/ before relying on earlier readings."
	}
	const unchanged = "\nAfter refreshing the source, no captured file contents changed."
	if previous.SHA256 == current.SHA256 {
		return unchanged
	}

	// Snapshot entries are sorted by their slash-separated relative paths.
	changes := make(map[string]string)
	added, changed, absent := 0, 0, 0
	before := previous.Entries
	for _, file := range current.Entries {
		for len(before) > 0 && before[0].Path < file.Path {
			absent++
			before = before[1:]
		}
		if len(before) == 0 || before[0].Path != file.Path {
			changes[file.Path] = "added"
			added++
			continue
		}
		if before[0].SHA256 != file.SHA256 {
			changes[file.Path] = "changed"
			changed++
		}
		before = before[1:]
	}
	absent += len(before)
	if len(changes) == 0 && absent == 0 {
		return unchanged
	}
	for i, item := range surface {
		if list, ok := item.(tools.ListFiles); ok {
			list.SourceChanges = changes
			surface[i] = list
		}
	}
	return fmt.Sprintf("\nSource refreshed since the previous revision. %d added, %d changed, %d no longer captured. Earlier file results are historical. Check source_changes from list_files on source and read relevant updates. These marks describe file changes only. Match each update to its subject and retain unaffected facts. Apply the user's request and saved constraints across the remaining options. Give the requested outcome. Ask if a missing criterion or unresolved conflict would change it.", added, changed, absent)
}
