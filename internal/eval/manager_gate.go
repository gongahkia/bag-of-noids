package eval

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

const ManagerGateAttempts = 2

//go:embed testdata/specialist-routing-v1
var managerRoutingCorpus embed.FS

func PrepareManagerGateCorpus(directory string) (string, WorkDataset, error) {
	contents, err := fs.Sub(managerRoutingCorpus, "testdata/specialist-routing-v1")
	if err != nil {
		return "", WorkDataset{}, err
	}
	if err := os.CopyFS(directory, contents); err != nil {
		return "", WorkDataset{}, err
	}
	path := filepath.Join(directory, "dataset.json")
	dataset, err := LoadWorkDataset(path)
	return path, dataset, err
}

type ManagerGateResult struct {
	Version        int                  `json:"version"`
	Status         string               `json:"status"`
	Provider       string               `json:"provider"`
	Model          string               `json:"model"`
	Harness        string               `json:"harness"`
	Context        *agent.ContextPolicy `json:"context,omitempty"`
	DatasetSHA256  string               `json:"dataset_sha256"`
	Attempts       int                  `json:"attempts_per_case"`
	RequiredTrials int                  `json:"required_trials"`
	ObservedTrials int                  `json:"observed_trials"`
	VerifiedTrials int                  `json:"verified_trials"`
	CorrectRoutes  int                  `json:"correct_routes"`
	VerifiedRoutes int                  `json:"verified_routes"`
	SetupIssue     string               `json:"setup_issue,omitempty"`
	CoverageIssues []string             `json:"coverage_issues,omitempty"`
	Trials         []ManagerGateTrial   `json:"trials,omitempty"`
}

type ManagerGateTrial struct {
	CaseID     string `json:"case_id"`
	Attempt    int    `json:"attempt"`
	Result     string `json:"result"`
	Execution  string `json:"execution"`
	DurationMS int64  `json:"duration_ms"`
}

// ScoreManagerGate requires the complete live corpus and independently checks
// each attempt's route and outcome. Partial reports remain useful diagnostics.
func ScoreManagerGate(dataset WorkDataset, report WorkExperiment) ManagerGateResult {
	result := ManagerGateResult{
		Version: 1, Status: "not_qualified", Provider: report.Provider, Model: report.Model, Harness: report.Harness,
		DatasetSHA256: workHash(dataset), Attempts: ManagerGateAttempts, RequiredTrials: len(dataset.Cases) * ManagerGateAttempts,
		ObservedTrials: len(report.Trials),
	}
	if report.Scripted || report.Split != WorkSplitAll || report.Attempts != ManagerGateAttempts || !report.Delegation || report.BaselineNoGoal || len(report.DisabledRoles) != 0 ||
		report.CLIWorkers != "fixtures" || !slices.Equal(report.CLIRoles, []string{"cli_codex", "cli_opencode"}) || report.DatasetSHA256 != result.DatasetSHA256 {
		result.CoverageIssues = append(result.CoverageIssues, "expected the complete live routing corpus with both controlled CLI workers")
	}
	type expectedCase struct {
		digest string
		grades []WorkGrader
	}
	cases := make(map[string]expectedCase, len(dataset.Cases))
	for _, c := range dataset.Cases {
		cases[c.ID] = expectedCase{digest: workHash(c), grades: c.Graders}
	}
	type key struct {
		id      string
		attempt int
	}
	seen := make(map[key]bool, result.RequiredTrials)
	var modelRequests int
	for _, trial := range report.Trials {
		modelRequests += trial.Usage.ModelRequests
		id := key{trial.CaseID, trial.Trial}
		expected, exists := cases[id.id]
		if !exists || expected.digest != trial.CaseSHA256 || id.attempt < 1 || id.attempt > ManagerGateAttempts || seen[id] {
			result.CoverageIssues = append(result.CoverageIssues, fmt.Sprintf("unexpected or duplicate attempt %s/%d", id.id, id.attempt))
			continue
		}
		seen[id] = true
		item := ManagerGateTrial{CaseID: id.id, Attempt: id.attempt, Execution: trial.ExecutionCategory, DurationMS: trial.DurationMS}
		route, routed, verified := managerTrialRoute(trial.Grades)
		if routed {
			result.CorrectRoutes++
		}
		if verified {
			result.VerifiedRoutes++
		}
		switch {
		case trial.ExecutionCategory != "completed":
			item.Result = "execution_failed"
		case trial.Usage.ModelRequests == 0:
			item.Result = "inference_unverified"
		case !route:
			item.Result = "route_evidence_missing"
		case !routed:
			item.Result = "wrong_route"
		case !verified:
			item.Result = "unverified_route"
		case !managerTrialHasOutcomeEvidence(trial.Grades, expected.grades):
			item.Result = "outcome_evidence_missing"
		case trial.Status != "passed" || slices.ContainsFunc(trial.Grades, func(g Grade) bool { return !g.Passed }):
			item.Result = "outcome_failed"
		default:
			item.Result = "passed"
			result.VerifiedTrials++
		}
		result.Trials = append(result.Trials, item)
	}
	if len(seen) != result.RequiredTrials {
		result.CoverageIssues = append(result.CoverageIssues, fmt.Sprintf("missing %d required attempts", result.RequiredTrials-len(seen)))
	}
	if modelRequests == 0 {
		result.Status = "blocked"
	} else if result.RequiredTrials > 0 && result.VerifiedTrials == result.RequiredTrials && len(result.CoverageIssues) == 0 {
		result.Status = "qualified"
	}
	return result
}

func managerTrialHasOutcomeEvidence(observed []Grade, expected []WorkGrader) bool {
	// Work appends source and transaction integrity before the case's graders.
	if len(observed) != len(expected)+2 || observed[0].Kind != "source_integrity" || observed[1].Kind != "transaction_history" {
		return false
	}
	for i, grader := range expected {
		if observed[i+2].Kind != grader.Kind {
			return false
		}
	}
	return true
}

func managerTrialRoute(grades []Grade) (found, correct, verified bool) {
	for _, grade := range grades {
		if grade.Kind != "work_route" {
			continue
		}
		if found || grade.Route == nil {
			return false, false, false
		}
		found = true
		correct = grade.Route.ChoiceCorrect
		verified = correct && grade.Route.ExecutionVerified && grade.Passed
	}
	return found, correct, verified
}

func WriteManagerGateResult(directory string, result ManagerGateResult) error {
	return writeJSON(filepath.Join(directory, "qualification.json"), result, "local manager qualification")
}
