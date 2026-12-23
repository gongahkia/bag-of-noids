package workrun

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

const failureRecoveryPrompt = `When a tool or specialist fails, keep ownership of the task. Inspect the returned error and available diagnostics, distinguish a transient failure from invalid arguments, missing setup, or an access boundary, and correct what you can within existing authority. Retry only when evidence suggests it can help; do not repeat an unchanged failing call. A specialist's completed transport status does not prove it completed the assignment: inspect its findings for denied tools, inaccessible paths and unperformed diagnostics. Consult list_agents capabilities before reassignment. When the user permits provider substitution, fresh read-only start_agent assignments can include an ordered fallbacks array of up to two configured fallback_safe specialists. The host switches only after confirmed pre-execution failures and records every switch; model-turn failures still require inspection, not automatic replay. File-only adapters cannot run host-status commands; use a configured command-capable specialist such as cli_codex for those diagnostics when permitted. Use another available permitted approach when appropriate, but honor an explicitly requested specialist or provider. If the user has already authorized fallback, proceed to that configured alternative and disclose the switch; otherwise disclose any proposed substitution. Never invent an available adapter or enable a new provider implicitly. Do not hand the problem back with "ask me to retry" while useful authorized investigation remains. Stop when the task is complete, the user stops it, the existing budget is exhausted, or further progress requires unavailable credentials, denied access, or a user decision. Never bypass permissions, change provider/account configuration without authorization, or replay an external action with an unknown outcome; inspect its receipt or reconcile first. Report the concrete blocker, recovery attempts and remaining work honestly.`

// Give foreground work one additional planning opportunity after observed
// failures. This never replays a tool or increases the run's existing budget.
type failureRecovery struct {
	mu               sync.Mutex
	tools            map[failedObservation]struct{}
	specialistFailed bool
	prompted         bool
}

type failedObservation struct {
	task, tool string
	arguments  [32]byte
}

func (r *failureRecovery) observeTool(event agent.Event) {
	if event.ToolCall == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.prompted || event.ToolError == "" && len(r.tools) == 0 {
		return
	}
	key := failedObservation{event.TaskID, event.ToolCall.Name, sha256.Sum256([]byte(agent.CanonicalToolArguments(event.ToolCall.Arguments)))}
	if event.ToolError != "" {
		if r.tools == nil {
			r.tools = make(map[failedObservation]struct{})
		}
		r.tools[key] = struct{}{}
		return
	}
	if _, pending := r.tools[key]; !pending {
		return
	}
	// A matching native observation can resolve its own failure. A write or
	// ambiguous external receipt still requires the owning verification path.
	switch key.tool {
	case "read_file", "list_files", "search_files", "extract_document", "inspect_table", "read_evidence", "sum_table", "calculate", "calculate_overlap", availabilityTool:
		var result *struct {
			OK *bool `json:"ok"`
		}
		if json.Unmarshal([]byte(event.ToolResult), &result) == nil && result != nil && (result.OK == nil || *result.OK) {
			delete(r.tools, key)
		}
	}
}

func (r *failureRecovery) recordSpecialistFailure() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.specialistFailed = true
}

func (r *failureRecovery) check() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.prompted || !r.specialistFailed && len(r.tools) == 0 {
		return nil
	}
	r.prompted = true
	return errors.New("A tool or specialist failure is unresolved. Assess whether a useful authorized recovery step remains. Use the tool or worker result to correct the inputs, choose a different permitted approach, or verify a focused specialist result. For uncertain effects, inspect the receipt before any retry. Report the concrete blocker when further progress needs user input.")
}

func (r *failureRecovery) completion(previous func([]agent.Message) error) func([]agent.Message) error {
	return func(messages []agent.Message) error {
		var verification error
		if previous != nil {
			verification = previous(messages)
		}
		if errors.Is(verification, context.Canceled) || errors.Is(verification, context.DeadlineExceeded) {
			return verification
		}
		recovery := r.check()
		if verification != nil && recovery != nil {
			return fmt.Errorf("%w\n%s", verification, recovery)
		}
		if verification != nil {
			return verification
		}
		return recovery
	}
}
