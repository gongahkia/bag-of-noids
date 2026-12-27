package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/eval"
)

func TestEachAnswerGetsItsNoidAndABadOneIsLeftOut(t *testing.T) {
	var options lookOptions
	if err := json.Unmarshal([]byte(lookOptionsFixture), &options); err != nil {
		t.Fatal(err)
	}
	color := options.Colors[0].ID
	answer := `{"noids":[{"thing":"a clock","line":"clock","points":"","color":"` + color + `"},{"thing":"a hill","line":"","points":"10 80, 50 10!, 90 80 / @ 42 58, 58 58","color":"` + color + `"},{"thing":"a speck","line":"","points":"1 1, 2 2, 3 1","color":"` + color + `"}]}`
	model := &eval.ScriptedModel{Turns: []agent.Turn{{Text: answer}}}
	drawn, err := drawAnswers(t.Context(), model, options, "When?", []string{"Now", "Later", "Never"})
	if err != nil || len(drawn) != 3 || drawn[0].Line != "clock" || drawn[1].Points == "" || drawn[2] != (answerNoid{}) {
		t.Fatalf("drawn = %+v %v", drawn, err)
	}
	short := `{"noids":[{"thing":"a clock","line":"clock","points":"","color":"` + color + `"}]}`
	if _, err := drawAnswers(t.Context(), &eval.ScriptedModel{Turns: []agent.Turn{{Text: short}, {Text: short}}}, options, "When?", []string{"Now", "Later"}); err == nil {
		t.Fatal("one noid was accepted for two answers")
	}
}

func TestDrawingAnswersIsOnUntilItIsSwitchedOff(t *testing.T) {
	t.Setenv("BAG_OF_NOIDS_CONFIG_DIR", t.TempDir())
	for _, step := range []struct{ do, want string }{{"status", "true"}, {"off", "false"}, {"status", "false"}} {
		var out bytes.Buffer
		if err := answerNoidsCommand(t.Context(), []string{step.do}, nil, &out); err != nil || !strings.Contains(out.String(), step.want) {
			t.Fatalf("%s = %s %v", step.do, out.String(), err)
		}
	}
	var out bytes.Buffer // switched off, it never reaches a model
	if err := answerNoidsCommand(t.Context(), nil, strings.NewReader(`{"question":"When?","answers":["Now","Later"]}`), &out); err != nil || strings.TrimSpace(out.String()) != `{"noids":[]}` {
		t.Fatalf("off = %s %v", out.String(), err)
	}
}
