package names

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFoldersFromBeforeTheRenameStayInUse(t *testing.T) {
	root := t.TempDir()
	if Data(root) != "bag-of-noids" || App(root) != "Bag of Noids" || Project(root) != ".bag-of-noids" {
		t.Fatal("a fresh root did not get the current names")
	}
	repository := filepath.Join(root, "project")
	if Runs(repository) != repository+"-bag-of-noids-runs" {
		t.Fatal("a fresh project did not get the current runs folder")
	}
	for _, name := range []string{"hot-cross-buns", "Hot Cross Buns", ".hot-cross-buns", "project-hot-cross-buns-runs"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if Data(root) != "hot-cross-buns" || App(root) != "Hot Cross Buns" || ProjectFile(root, "mcp.json") != ".hot-cross-buns/mcp.json" || Runs(repository) != repository+"-hot-cross-buns-runs" {
		t.Fatal("a folder made under the former name was left behind")
	}
	// A project that has both uses the current one.
	if err := os.Mkdir(filepath.Join(root, ".bag-of-noids"), 0o700); err != nil {
		t.Fatal(err)
	}
	if Project(root) != ".bag-of-noids" {
		t.Fatal("the current project folder did not win")
	}
	for path, want := range map[string]bool{".bag-of-noids": true, ".hot-cross-buns/mcp.json": true, ".bag-of-noidsignore": false, "src/.bag-of-noids": false} {
		if InProject(path) != want {
			t.Fatalf("InProject(%q) = %v", path, !want)
		}
	}
}

func TestFormerVariablesCountUnlessTheCurrentOneIsSet(t *testing.T) {
	t.Setenv("HOT_CROSS_BUNS_NAMES_ONE", "old")
	t.Setenv("HOT_CROSS_BUNS_NAMES_TWO", "old")
	t.Setenv("BAG_OF_NOIDS_NAMES_TWO", "new")
	t.Cleanup(func() { os.Unsetenv("BAG_OF_NOIDS_NAMES_ONE") })
	AdoptEnvironment()
	if os.Getenv("BAG_OF_NOIDS_NAMES_ONE") != "old" || os.Getenv("BAG_OF_NOIDS_NAMES_TWO") != "new" {
		t.Fatal("variables were not carried over")
	}
}
