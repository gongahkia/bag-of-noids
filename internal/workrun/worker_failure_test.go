package workrun

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"github.com/gongahkia/bag-of-noids/internal/orchestrator"
)

func TestAStoppedWorkerSaysWhy(t *testing.T) {
	request := Request{StateDir: t.TempDir(), RunID: "run", SourcePath: t.TempDir(), MaxSteps: 1}
	_, err := runWorkWorker(t.Context(), request, "policy", time.Now, func(agent.Event) {}, func(context.Context) (agent.Result, error) {
		return agent.Result{FinalText: "done", Steps: 1}, os.RemoveAll(filepath.Join(request.StateDir, names.Data(request.StateDir), "tasks")) // its result cannot be saved
	}, func(orchestrator.Record) {})
	if err == nil || !strings.HasPrefix(err.Error(), "the Work worker stopped before returning a result: ") {
		t.Fatal(err)
	}
}
