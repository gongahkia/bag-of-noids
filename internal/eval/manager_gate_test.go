package eval

import (
	"path/filepath"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func TestManagerGateRequiresEveryVerifiedLiveAttempt(t *testing.T) {
	_, dataset, err := PrepareManagerGateCorpus(filepath.Join(t.TempDir(), "fixtures"))
	if err != nil {
		t.Fatal(err)
	}
	if len(dataset.Cases) != 10 {
		t.Fatalf("got %d routing cases", len(dataset.Cases))
	}
	for _, check := range []struct {
		name, status, firstResult string
		alter                     func(*WorkExperiment)
	}{
		{"qualified", "qualified", "passed", func(*WorkExperiment) {}},
		{"scripted", "not_qualified", "passed", func(r *WorkExperiment) { r.Scripted = true }},
		{"subset", "not_qualified", "passed", func(r *WorkExperiment) { r.Trials = r.Trials[:len(r.Trials)-1] }},
		{"duplicate", "not_qualified", "passed", func(r *WorkExperiment) { r.Trials[1] = r.Trials[0] }},
		{"changed fixture", "not_qualified", "passed", func(r *WorkExperiment) { r.Trials[0].CaseSHA256 = "changed" }},
		{"wrong route", "not_qualified", "wrong_route", func(r *WorkExperiment) { r.Trials[0].Grades[2].Route.ChoiceCorrect = false }},
		{"missing receipt", "not_qualified", "unverified_route", func(r *WorkExperiment) { r.Trials[0].Grades[2].Route.ExecutionVerified = false }},
		{"missing outcome evidence", "not_qualified", "outcome_evidence_missing", func(r *WorkExperiment) { r.Trials[0].Grades = r.Trials[0].Grades[:3] }},
		{"wrong answer", "not_qualified", "outcome_failed", func(r *WorkExperiment) { r.Trials[0].Grades[3].Passed = false }},
		{"timeout", "not_qualified", "execution_failed", func(r *WorkExperiment) { r.Trials[0].ExecutionCategory = "timeout" }},
		{"no model requests", "blocked", "inference_unverified", func(r *WorkExperiment) {
			for i := range r.Trials {
				r.Trials[i].Usage = agent.Usage{}
			}
		}},
	} {
		t.Run(check.name, func(t *testing.T) {
			report := WorkExperiment{
				Provider: "local", Model: "manager", Attempts: ManagerGateAttempts, DatasetSHA256: workHash(dataset),
				Split: WorkSplitAll, Delegation: true, CLIWorkers: "fixtures", CLIRoles: []string{"cli_codex", "cli_opencode"},
			}
			for _, c := range dataset.Cases {
				for n := 1; n <= ManagerGateAttempts; n++ {
					trial := WorkTrial{CaseID: c.ID, CaseSHA256: workHash(c), Trial: n, Status: "passed", ExecutionCategory: "completed", Usage: agent.Usage{ModelRequests: 1},
						Grades: []Grade{{Kind: "source_integrity", Passed: true}, {Kind: "transaction_history", Passed: true}}}
					for _, grader := range c.Graders {
						grade := Grade{Kind: grader.Kind, Passed: true}
						if grade.Kind == "work_route" {
							grade.Route = &WorkRouteResult{ChoiceCorrect: true, ExecutionVerified: true}
						}
						trial.Grades = append(trial.Grades, grade)
					}
					report.Trials = append(report.Trials, trial)
				}
			}
			check.alter(&report)
			result := ScoreManagerGate(dataset, report)
			if result.Status != check.status || result.RequiredTrials != 20 || result.Trials[0].Result != check.firstResult {
				t.Fatalf("status %s, required %d, first trial %+v", result.Status, result.RequiredTrials, result.Trials[0])
			}
		})
	}
}

func TestManagerCorpusAnswerChecksAcceptObservedParaphrase(t *testing.T) {
	_, dataset, err := PrepareManagerGateCorpus(filepath.Join(t.TempDir(), "fixtures"))
	if err != nil {
		t.Fatal(err)
	}
	c := dataset.Cases[0]
	if c.ID != "explain-without-tools" {
		t.Fatal("expected the direct conversational case first")
	}
	for _, answer := range []struct {
		text string
		pass bool
	}{
		{"An idempotent operation can be repeated multiple times without changing the result.", true},
		{"Retrying an idempotent operation has the same effect.", true},
		{"Idempotent operations can be repeated until the client receives a response.", false},
	} {
		outcome := workrun.Outcome{Result: agent.Result{FinalText: answer.text}}
		pass := true
		for _, grader := range c.Graders {
			if grader.Kind == "final_regex" && !gradeWork(grader, outcome, nil, c.Contract).Passed {
				pass = false
			}
		}
		if pass != answer.pass {
			t.Fatalf("grade %t for %q, want %t", pass, answer.text, answer.pass)
		}
	}
}
