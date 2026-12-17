package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/eval"
	"github.com/gongahkia/hot-cross-buns/internal/sandbox"
)

func TestSpecialistRoutingCorpusThroughCLIAdapters(t *testing.T) {
	if _, err := sandbox.StrictAvailability(); err != nil {
		t.Skip(err)
	}
	reportDir := filepath.Join(t.TempDir(), "report")
	dataset := "../../internal/eval/testdata/specialist-routing-v1/dataset.json"
	if err := workEvalCommand([]string{"run", dataset, "--id", "routing-control", "--split", "all", "--cli-fixtures", "--report-dir", reportDir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	report, err := eval.LoadWorkExperiment(filepath.Join(reportDir, "experiment.json"))
	if err != nil || report.Total != 10 || report.Passed != report.Total || report.CLIWorkers != "fixtures" || !strings.Contains(eval.WorkSummary(report), "Correct choices: 10/10; verified routes: 10/10") {
		t.Fatalf("unexpected routing experiment: %v, %d/%d", err, report.Passed, report.Total)
	}
}
