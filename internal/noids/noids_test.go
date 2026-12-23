package noids

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestNoidsAreKeptAndChangedByWhoReadThemLast(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if list, err := store.List(); err != nil || len(list) != 0 {
		t.Fatalf("empty store = %v %v", list, err)
	}
	added, err := store.Add(Noid{Name: "  Deep   Research ", Purpose: "Looks things up.", Look: map[string]string{"shape": "star"}})
	if err != nil || added.ID != "noid_deep_research" || added.Name != "Deep Research" {
		t.Fatalf("added = %+v %v", added, err)
	}
	if _, err := store.Add(Noid{Name: "deep research", Purpose: "Again."}); err == nil {
		t.Fatal("two noids share a name")
	}
	// The id, which past tasks point at, outlives a rename and is not reused.
	renamed := added
	renamed.Name = "Scout"
	if err := store.Update(renamed, added.Digest()); err != nil {
		t.Fatal(err)
	}
	if err := store.Update(added, added.Digest()); !errors.Is(err, ErrChanged) {
		t.Fatalf("a stale change was saved: %v", err)
	}
	second, err := store.Add(Noid{Name: "Deep Research", Purpose: "Another."})
	if err != nil || second.ID != "noid_deep_research_2" {
		t.Fatalf("second = %+v %v", second, err)
	}
	if err := store.Remove(added.ID, added.Digest()); !errors.Is(err, ErrChanged) {
		t.Fatalf("a stale removal went through: %v", err)
	}
	if err := store.Remove(added.ID, renamed.Digest()); err != nil || store.Find(added.ID) != nil || store.Find(second.ID) == nil {
		t.Fatal("removal kept or lost the wrong noid", err)
	}
	if noid, err := store.Add(Noid{Name: "研究", Purpose: "Looks things up."}); err != nil || !ValidID(noid.ID) {
		t.Fatalf("a name without latin letters = %+v %v", noid, err)
	}
}

func TestNoidsRefuseWhatCannotBeShownOrStored(t *testing.T) {
	store, _ := Open(t.TempDir())
	for name, noid := range map[string]Noid{
		"no name":           {Purpose: "x"},
		"no purpose":        {Name: "x"},
		"markup":            {Name: "<b>x</b>", Purpose: "x"},
		"long name":         {Name: strings.Repeat("x", NameLength+1), Purpose: "x"},
		"long instructions": {Name: "x", Purpose: "x", Instructions: strings.Repeat("x", MaxInstructions+1)},
		"control text":      {Name: "x", Purpose: "x\x1b[2J"},
		"odd look":          {Name: "x", Purpose: "x", Look: map[string]string{"Shape!": "star"}},
	} {
		if _, err := store.Add(noid); err == nil {
			t.Errorf("%s was saved", name)
		}
	}
	for i := range Most {
		if _, err := store.Add(Noid{Name: "n" + strings.Repeat("a", i%20) + string(rune('a'+i%26)), Purpose: "x"}); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := store.Add(Noid{Name: "one more", Purpose: "x"}); err == nil {
		t.Fatal("the bag has no limit")
	}
}

func TestADamagedFileIsReportedAndNeverOverwritten(t *testing.T) {
	store, _ := Open(t.TempDir())
	if _, err := store.Add(Noid{Name: "x", Purpose: "x"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.directory, fileName)
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add(Noid{Name: "y", Purpose: "y"}); err == nil {
		t.Fatal("a damaged file was replaced")
	}
	if data, _ := os.ReadFile(path); string(data) != "{" {
		t.Fatal("the damaged file changed")
	}
}

func TestManyChatsCanAddNoidsAtOnce(t *testing.T) {
	store, _ := Open(t.TempDir())
	var group sync.WaitGroup
	for i := range 8 {
		group.Go(func() {
			if _, err := store.Add(Noid{Name: "n" + string(rune('a'+i)), Purpose: "x"}); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if list, _ := store.List(); len(list) != 8 {
		t.Fatalf("kept %d of 8", len(list))
	}
}

func TestIdeasCanBeAddedAsTheyAre(t *testing.T) {
	store, _ := Open(t.TempDir())
	for _, idea := range Ideas {
		noid, err := store.Add(idea)
		if err != nil {
			t.Fatal(idea.Name, err)
		}
		if prompt := noid.Prompt(); !strings.Contains(prompt, noid.Instructions) || !strings.Contains(prompt, "never add tools, access, permission or approval") {
			t.Fatal("prompt lost its words or its limits")
		}
	}
}
