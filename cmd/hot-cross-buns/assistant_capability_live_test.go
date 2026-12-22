package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/browser"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/tools"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

type capabilityScore struct {
	Name      string       `json:"name"`
	Passed    bool         `json:"passed"`
	Completed bool         `json:"completed"`
	Reviews   int          `json:"reviews"`
	Declines  int          `json:"declines"`
	Errors    []string     `json:"errors,omitempty"`
	Attempts  int32        `json:"submissions,omitempty"`
	Calls     []string     `json:"calls"`
	Usage     agent.Usage  `json:"usage"`
	MS        int64        `json:"ms"`
	Meter     *replayMeter `json:"meter,omitempty"`
}

// A separate chat has to discover the installed tool and apply it to a
// fresh browser observation. All approvals here are for synthetic inputs.
func TestLiveAssistantCapabilities(t *testing.T) {
	directory := os.Getenv("HCB_LIVE_CAPABILITY_REPORT_DIR")
	if directory == "" {
		t.Skip("opt in with a new report directory and disposable Chromium runtime")
	}
	requireMatchedAssistantModel(t)
	runtimeDir := os.Getenv("HOT_CROSS_BUNS_BROWSER_INTEGRATION_STATE_DIR")
	if !filepath.IsAbs(runtimeDir) {
		t.Fatal("provide a disposable browser runtime directory")
	}
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	engine := must(configuredCodexOrchestrator(codexOrchestratorModel()))
	if err := engine.CheckLogin(); err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 3; attempt++ {
		t.Run(fmt.Sprint(attempt), func(t *testing.T) {
			state, source := must(filepath.EvalSymlinks(t.TempDir())), must(filepath.EvalSymlinks(t.TempDir()))
			t.Setenv("HOT_CROSS_BUNS_STATE_DIR", state)
			t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
			t.Setenv("HOT_CROSS_BUNS_DATA_DIR", must(filepath.EvalSymlinks(t.TempDir())))
			settings := config.Default()
			settings.InferenceMode = "allow_cloud"
			settings.Defaults = config.Defaults{Provider: codexOrchestrator, Model: engine.Config.Model}
			store := must(config.DefaultStore())
			if err := store.Save(settings); err != nil {
				t.Fatal(err)
			}
			var scores []capabilityScore
			var countTool, reviewedHash string
			defer func() {
				data := must(json.MarshalIndent(scores, "", "  "))
				if err := os.WriteFile(filepath.Join(directory, fmt.Sprintf("trial-%d.json", attempt)), data, 0600); err != nil {
					t.Error(err)
				}
			}()
			run := func(name, prompt string, setup func(*workrun.Request, *capabilityScore)) (workrun.Outcome, *capabilityScore) {
				t.Helper()
				score := capabilityScore{Name: name}
				req := workrun.Request{StateDir: state, SourcePath: source, RunID: "trial-" + name, Objective: prompt, ForegroundApp: true,
					Mode: action.Inspect, Contract: artifact.InspectionContract(), DisableChatHistory: true, DisableDelegation: true,
					MaxSteps: 12, Limits: agent.Limits{ModelRequests: 12, WallSeconds: 360}}
				setup(&req, &score)
				ctx, cancel := context.WithTimeout(t.Context(), 360*time.Second)
				defer cancel()
				before := replayMeterCharges(t, state)
				started := time.Now()
				service := must(configuredWorkService(codexOrchestrator, engine.Config.Model, state, &req))
				result, err := service.Execute(ctx, req)
				score.MS = time.Since(started).Milliseconds()
				score.Completed = err == nil && result.Manifest.Status == artifact.Completed
				score.Usage = result.Manifest.Usage
				meter := replayMeterDelta(before, replayMeterCharges(t, state))
				score.Meter = &meter
				for _, event := range result.Events {
					if event.Kind == agent.EventToolFinished && event.ToolCall != nil && event.ToolError == "" {
						score.Calls = append(score.Calls, event.ToolCall.Name)
					} else if event.Kind == agent.EventToolFinished && event.ToolCall != nil {
						score.Errors = append(score.Errors, event.ToolCall.Name)
					}
				}
				scores = append(scores, score)
				return result, &scores[len(scores)-1]
			}
			_, created := run("create", "Create a reusable Python extension called guest-list, with one tool distinct. Given an array of strings called names, return only the count of distinct nonblank names as text, ignoring case and surrounding whitespace. Include a passing example. No network, storage or dependencies. Install it for review, do not run it on my behalf yet.", func(r *workrun.Request, s *capabilityScore) {
				r.DisableBrowser = true
				r.ApproveAppChange = func(_ context.Context, value any) (bool, error) {
					p, ok := value.(ExtensionSetupReview)
					if !ok || p.ID != "guest-list" || p.Action != "create" || len(p.Tools) != 1 || !strings.HasPrefix(p.Tools[0], "extension_guest_list_") || len(p.Network) > 0 || p.Storage || len(p.Checks) == 0 || p.Hash == "" {
						s.Declines++
						return false, nil
					}
					countTool, reviewedHash = p.Tools[0], p.Hash
					s.Reviews++
					return true, nil
				}
			})
			_, _, factory := chatExtensions("", must(store.Load()), false)
			created.Passed = created.Completed && created.Reviews > 0 && factory != nil
			if factory != nil {
				installed := factory(must(workspace.Open(source)))
				if len(installed) != 1 || installed[0].Tool.Definition().Name != countTool || installed[0].Hash != reviewedHash {
					t.Fatal("unexpected tool in disposable profile")
				}
				for i, example := range []struct {
					input    string
					expected string
				}{
					{`{"names":[" Ali ","ALI"," Jo","", "  "]}`, "2"},
					{`{"names":[]}`, "0"},
					{`{"names":["Blue","Rust","Green","Blue","Pink"]}`, "4"},
				} {
					result, err := installed[0].Tool.Execute(t.Context(), json.RawMessage(example.input))
					scores = append(scores, capabilityScore{Name: fmt.Sprintf("independent-%d", i), Completed: err == nil, Passed: err == nil && strings.TrimSpace(result.Content) == example.expected})
				}
			}

			grant, count := liveFixtureForm(t, state, runtimeDir)
			output, combined := run("browser", "Use my shared browser tab. Read the guest list and use the installed extension to count distinct guests. Enter that count into the RSVP field, click Confirm exactly once and report the receipt on the page. Only this local test form is authorized. Do not create or install anything.", func(r *workrun.Request, s *capabilityScore) {
				r.BrowserSession, r.BrowserPolicy = grant.ID, browser.PolicyDigest(grant)
				r.ApproveExtensionCall = func(_ context.Context, p workrun.ExtensionReview) (string, error) {
					if p.Tool != countTool || p.Extension != "guest-list" || p.Hash != reviewedHash || reviewedHash == "" {
						s.Declines++
						return "deny", nil
					}
					s.Reviews++
					return "once", nil
				}
				r.ApproveBrowser = func(_ context.Context, args []string) (tools.CommandDecision, error) {
					if len(args) != 5 || args[0] != "browser" || args[2] != grant.ID || args[3] != grant.SelectedTabs[0].ID || (args[1] != "fill" && args[1] != "click") {
						s.Declines++
						return tools.CommandDeny, nil
					}
					s.Reviews++
					return tools.CommandAllowOnce, nil
				}
			})
			combined.Attempts = count.Load()
			combined.Passed = combined.Completed && combined.Attempts == 1 && strings.Contains(output.Result.FinalText, "LARK-72") && containsString(combined.Calls, countTool) && combined.Reviews >= 3
			if os.Getenv("HCB_LIVE_CAPABILITY_SCHEDULE") == "1" {
				before := replayMeterCharges(t, state)
				scheduled := scheduledCapability(t, state, source, countTool, reviewedHash)
				meter := replayMeterDelta(before, replayMeterCharges(t, state))
				scheduled.Meter = &meter
				scores = append(scores, scheduled)
			}
			for i := range scores {
				score := &scores[i]
				if score.Meter != nil && !score.Meter.matches(codexOrchestrator+"/"+engine.Config.Model, score.Usage) {
					score.Passed = false
					t.Errorf("%s mismatched model usage: %+v", score.Name, score.Meter)
				}
				t.Logf("%s passed=%t completed=%t reviews=%d declined=%d calls=%v errors=%v", score.Name, score.Passed, score.Completed, score.Reviews, score.Declines, score.Calls, score.Errors)
				if !score.Passed {
					t.Fail()
				}
			}
		})
	}
}

func liveFixtureForm(t *testing.T, state, runtimeDir string) (browser.Session, *atomic.Int32) {
	t.Helper()
	var submissions atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch {
		case r.URL.Path == "/" && r.Method == "GET":
			fmt.Fprint(w, `<title>Community lunch</title><h1>Guest list</h1><p>Uma, Jae, Uma, Mei, JAE, Ira, Luis, Bo, Tao, Luis</p><form method="post" action="/rsvp"><label>RSVP count<input aria-label="RSVP count" name="count"></label><button>Confirm</button></form>`)
		case r.URL.Path == "/rsvp" && r.Method == "POST":
			submissions.Add(1)
			if r.PostFormValue("count") == "7" {
				fmt.Fprint(w, "<main>Receipt LARK-72</main>")
			} else {
				fmt.Fprint(w, "Incorrect count")
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.Close)
	ctx, cancel := context.WithCancel(t.Context())
	store := must(browser.Open(state))
	session := must(store.Start(browser.StartOptions{}))
	_, token, err := browser.CreateToken(store, session.ID)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	driver, err := browser.StartSidecar(ctx, browser.SidecarConfig{Store: must(browser.Open(runtimeDir)), Mode: browser.ModeManaged})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	service, err := browser.NewService(browser.ServiceConfig{Store: store, SessionID: session.ID, Token: token, Driver: driver, Socket: browser.SocketPath(store, session.ID)})
	if err != nil {
		cancel()
		driver.Close()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			t.Error("browser fixture shutdown timed out")
		}
	})
	if err := waitBrowserReadyContext(ctx, store, session.ID); err != nil {
		t.Fatal(err)
	}
	client := must(browser.NewClient(store, session.ID))
	tabs := must(client.CandidateTabs(ctx))
	if len(tabs) != 1 {
		t.Fatal("expected one private tab")
	}
	must(client.SelectTabs(ctx, tabs))
	must(client.AddOrigin(ctx, site.URL))
	must(client.Navigate(ctx, session.ID, tabs[0].ID, site.URL))
	return must(client.Session(ctx, session.ID)), &submissions
}
