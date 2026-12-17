package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/retrieval"
)

func TestWorkProcessCanLimitModelAndRecallWithoutChangingSettings(t *testing.T) {
	state := t.TempDir()
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", state)
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("HOT_CROSS_BUNS_PI", "off")
	t.Setenv("HOT_CROSS_BUNS_ACP", "off")
	t.Setenv("HOT_CROSS_BUNS_PIN_WORK_MODEL", "")
	t.Setenv("HOT_CROSS_BUNS_BASIC_RECALL", "")
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("model selection should not run a model")
	}))
	defer server.Close()
	store, err := config.DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	settings := config.Default()
	settings.Defaults = config.Defaults{Provider: "custom-test", Model: "first"}
	settings.CustomProviders = []config.CustomProvider{{
		ID: "custom-test", BaseURL: server.URL + "/v1/chat/completions",
		Models: []string{"first", "second"}, DefaultModel: "first",
	}}
	if err = store.Save(settings); err != nil {
		t.Fatal(err)
	}
	checkWorkers := func(pinned bool, want int) {
		t.Helper()
		workers := configuredWorkWorkers(store, state, "custom-test/first", nil, pinned)
		if len(workers) != want || workers[0].Provider != "custom-test/first" {
			t.Errorf("pinned=%t: got %d workers, want %d and selected model first", pinned, len(workers), want)
		}
	}
	checkWorkers(false, 2)
	checkWorkers(true, 1)
	t.Setenv("HOT_CROSS_BUNS_PIN_WORK_MODEL", "1")
	checkWorkers(false, 1)
	if model, err := configuredEmbedderWithSettings(state, settings); model != nil || !errors.Is(err, retrieval.ErrBasicMatching) {
		t.Fatalf("default recall should be basic word matching: %T %v", model, err)
	}
	t.Setenv("HOT_CROSS_BUNS_BASIC_RECALL", "1")
	checkRecall := func() {
		t.Helper()
		if model, err := configuredEmbedderWithSettings(state, settings); model != nil || err == nil || !strings.Contains(err.Error(), "basic recall") {
			t.Errorf("expected basic recall, got %T and %v", model, err)
		}
	}
	checkRecall()
	settings.InferenceMode = "allow_cloud"
	settings.Embeddings = config.EmbeddingSettings{Provider: "openai", CloudUploadApproved: true, ChatHistoryUploadApproved: true}
	if err = store.Save(settings); err != nil {
		t.Fatal(err)
	}
	checkRecall()
	status, err := workRecallStatus(t.Context(), state)
	if err != nil || status.Ready || status.HistoryEmbeddings || !strings.Contains(status.Retrieval, "Basic word matching") {
		t.Errorf("basic recall status: ready=%t, history=%t, err=%v", status.Ready, status.HistoryEmbeddings, err)
	}
	saved, err := store.Load()
	if err != nil || saved.Embeddings != settings.Embeddings || saved.Defaults != settings.Defaults {
		t.Errorf("process controls changed saved settings: %v", err)
	}
}
