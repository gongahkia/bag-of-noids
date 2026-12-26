package workrun

import (
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/knowledge"
)

func TestSavedSkillsAreNamedWithoutTheirSteps(t *testing.T) {
	if savedSkillsContext(nil) != "" {
		t.Fatal("nothing saved should add nothing")
	}
	store, err := knowledge.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddSkillWithDependencies("plant-check", "Plant check", "Look up one plant.", "Private steps.", nil, nil); err != nil {
		t.Fatal(err)
	}
	skills, err := store.ListSkills(true)
	if err != nil {
		t.Fatal(err)
	}
	got := savedSkillsContext(skills)
	if !strings.Contains(got, `{"id":"plant-check","name":"Plant check","for":"Look up one plant."}`) || strings.Contains(got, "Private steps") {
		t.Fatal(got)
	}
}
