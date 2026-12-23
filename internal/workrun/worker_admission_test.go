package workrun

import (
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

type workerAdmissionFixture struct {
	*scriptedModel
	visual bool
	window int
}

func (m workerAdmissionFixture) SupportsVisualInput() bool { return m.visual }
func (m workerAdmissionFixture) ContextPolicy() agent.ContextPolicy {
	return agent.ContextPolicy{Window: m.window}
}

func TestWorkWorkerAdmissionChecksVisionAndInputBeforeRouting(t *testing.T) {
	textOnly := workerAdmissionFixture{scriptedModel: &scriptedModel{}, window: 32768}
	compact := workerAdmissionFixture{scriptedModel: &scriptedModel{}, visual: true, window: 2048}
	bigger := workerAdmissionFixture{scriptedModel: &scriptedModel{}, visual: true, window: 32768}
	candidates := []WorkerModel{{"text", textOnly}, {"compact", compact}, {"large", bigger}}
	request := Request{Objective: strings.Repeat("detail ", 600), Images: []agent.Image{{Name: "selection.png", MediaType: "image/png", Data: []byte("fixture")}}}
	got, err := chooseWorkWorker(t.Context(), nil, candidates, request, "", nil)
	if err != nil || got.Provider != "large" {
		t.Fatalf("worker = %q, %v", got.Provider, err)
	}
	if _, err := chooseWorkWorker(t.Context(), nil, candidates, request, "text", nil); err == nil {
		t.Fatal("an incompatible saved worker silently changed providers")
	}
}
