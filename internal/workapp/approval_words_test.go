package workapp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
	"github.com/gongahkia/bag-of-noids/internal/scheduleaccess"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func TestApprovalCardsSayWhatIsAllowed(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(home, "garden")
	for _, c := range []struct {
		kind, title, summary string
		preview              any
	}{
		{"file_access", "Change files in “garden”?", filepath.Join("~", "garden") + " · for mint.md", fileaccess.Review{Folder: folder, Path: filepath.Join(folder, "mint.md"), Access: "write", Operation: "write"}},
		{"file_access", "Read files in “garden”?", filepath.Join("~", "garden"), fileaccess.Review{Folder: folder, Path: folder, Access: "read", Operation: "list"}},
		{"schedule_change", "Schedule this?", "Water the mint · At 8:00 AM, every day", scheduleaccess.Review{Action: "create", Title: "Water the mint", Lines: []string{"When: At 8:00 AM, every day", "Task: water"}}},
	} {
		got := approvalMessage(workrun.Interaction{ID: 1, Kind: c.kind, Preview: c.preview}).result
		if got.Title != c.title || got.Summary != c.summary {
			t.Fatalf("%s: %q / %q", c.kind, got.Title, got.Summary)
		}
	}
}
