# Full Work evaluation

**Interface status:** Bag of Noids runs as a local browser app (`make run`). Shell examples below are source-checkout developer operations with an explicit internal opt-in; see [development instructions](DEVELOPMENT.md). They do not install or enable a public CLI.

`bag-of-noids work eval` evaluates target `work.v1` through the actual Work service,
manager, supervisor, Code adapter, tools, contracts, history, and delivery
store. It is Bag of Noids' only product evaluation runtime.

## Local experiments

```sh
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids work eval validate internal/eval/testdata/work-v1/dataset.json
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids work eval run internal/eval/testdata/work-v1/dataset.json \
  --id enabled --attempts 2 --report-dir /tmp/bag-of-noids-enabled
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids work eval run internal/eval/testdata/work-v1/dataset.json \
  --id holdout --split held-out --attempts 2 --report-dir /tmp/bag-of-noids-holdout
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids work eval run internal/eval/testdata/work-v1/dataset.json \
  --id disabled --attempts 2 --delegation=false --report-dir /tmp/bag-of-noids-disabled
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids work eval compare /tmp/bag-of-noids-disabled/experiment.json /tmp/bag-of-noids-enabled/experiment.json
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids work eval show /tmp/bag-of-noids-enabled/experiment.json
```


For a matched live comparison, build the runtime and select the same case,
provider, model, and limits for both arms. The pair runner retains each raw
experiment and invokes the existing comparison. Use `--first open` to reverse
the order on another run. Record model residency separately for cold/warm
local comparisons.

```sh
make runtime
node scripts/work-eval-pair.mjs internal/eval/testdata/user-work-v4/dataset.json \
  --provider PROVIDER --model MODEL --case payout-reconciliation \
  --max-model-requests 12 --timeout-seconds 150 --report-dir /tmp/noids-paired
```

Use a new report directory for each experiment. For example,
`--disable-role source_researcher` permits an individual role ablation. Unknown
or repeated roles are rejected before creating an experiment. Reports expose delegation/routing differences;
comparison requires the same dataset identity, number of trials, and scripted
versus live mode. The dataset identity includes source file contents and modes.
An optional declared `fixture_sha256` pins bytes and makes mismatch a validation
error. Fixture symlinks, paths outside the dataset, unknown graders, and invalid
contracts are rejected.

### Diagnose a failed run

Read the **Failure diagnostics** section in `report.txt`, or run `work eval
show` on the saved `experiment.json`. It shows the last model attempt, its
observed HTTP stage, time left at dispatch, tool and approval time, and any
structured validation rejection or guided extraction fallback. A context
rejection shows how many input tokens were estimated and how many were
available. The same summary appears in Work recovery when a timed-out task
is opened for inspection.

For per-attempt details, inspect `trace.json` at the trial's `trace_path` or the
`spans` embedded in its report. Chat Completions traces record connection,
request write, first response byte, response headers and body milestones when
observed. Times are offsets from HTTP dispatch. `context_deadline` means the
request context expired, and `http_timeout` means the client or transport timed
out while the outer context still had time. Waiting for a response can include
server queueing, model loading, prompt processing and generation. Those
provider phases are only shown when the provider supplies them. Failure
reasons use host-defined codes without adding prompts or raw response bodies.

The checked-in corpus contains 24 tasks, six in each family: evidence research,
tables/documents, code integration, and continuation/control. Each family has
four development and two held-out cases. The corpus covers conflicting sources,
missing evidence, extraction failure, secret exclusion, role authority, duplicate
and missing table values, exact decimals, independent/overlapping patches,
combined verifier failure, sequential conversation state, old-parent branches,
contract fidelity, budget exhaustion, and invalid tasks. Dedicated integration
tests additionally exercise connected/web evidence follow-ups, native Code
follow-ups with frozen project configuration, live approvals/control, scheduling
crash boundaries, and apply-time conflicts.

The separate [User Work benchmark](USER_WORK_BENCHMARK.md) contains eight
non-coding tasks with small realistic source folders. It probes whether Bag of Noids
can finish source comparison, action extraction, exact arithmetic, table
reconciliation, uncertainty handling, untrusted-source handling, continuation,
and CSV cleanup. Its scripted turns calibrate the harness and graders; live
model runs are needed to assess usefulness. All eight current cases are
development cases because each has been inspected during iteration.

The [expanded User Work benchmark](USER_WORK_V2_BENCHMARK.md) contains 21
non-coding tasks with briefs, email drafts, presentations, and a saved-web
source interpretation case. It retains the first eight probes and reserves four
new tasks as a held-out split.

The [30-task User Work benchmark](USER_WORK_V3_BENCHMARK.md) preserves those
21 cases and adds nine distinct jobs: inbox triage, scheduling across UTC and
SGT, policy comparison, survey analysis, budget scenarios, file cataloging,
transcript decision reversal, customer FAQ drafting, and a coordinated
internal/customer update. The nine new cases are six development and three
held-out tasks. Scripted checks calibrate the corpus; live model performance
has not yet been measured for version 3.

The [50-task User Work benchmark](USER_WORK_V4_BENCHMARK.md) keeps the prior
30 cases and adds document generation, visual/design assets, formula-driven
workbooks and charts, PDF intake, deck editing, batch file organization, and
longer research synthesis. New deterministic graders inspect document text,
workbook formulas, and chart presence. Its scripted pass rate is a harness check,
not a live usefulness score.

`development` is the default split. `held-out` and `all` require an explicit
`--split` selection; a development report retains only selected development
case metadata, rather than copying held-out scripts into its report directory.
This prevents routine iteration from accidentally consuming held-out material.

Scripted runs exercise product execution and grader mechanics. Disabling a tool
needed by a fixed script is an execution ablation; the resulting pass-rate change
is not evidence that delegation improves a live model's reasoning. No provider
quality threshold is selected from scripted measurements.

### Tool and specialist routing

The specialist-routing corpus tests choices made by the main Work agent.
It includes an answer requiring no tools, direct file and table tools, a
direct sandboxed command, an internal researcher, an independent CLI review,
a named CLI, capability-based CLI selection, and an unavailable requested CLI.
The unavailable case expects the official role list to confirm that Gemini is
absent and a response that respects the user's instruction to wait.

Each trial scores the route separately from the result. Manager tool events
identify attempted delegation and discovery, including unsuccessful attempts.
A verified specialist route requires the correct worker's completed result to
reach the manager and match the sealed worker receipt. The command case checks
the exact argument vector and zero exit status. The regular graders still
check source integrity, Work history and the user-facing answer. The report
records time to the route decision when observable and identifies trials
blocked before Work separately.

```sh
make runtime
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 runtime/bag-of-noids-runtime work eval run \
  internal/eval/testdata/specialist-routing-v1/dataset.json \
  --cli-fixtures --split all --id routing-control --report-dir /tmp/noids-routing-control

BAG_OF_NOIDS_INTERNAL_COMMANDS=1 runtime/bag-of-noids-runtime work eval run \
  internal/eval/testdata/specialist-routing-v1/dataset.json \
  --live --provider PROVIDER --model MODEL --cli-fixtures --agent-loop --split held-out \
  --max-model-requests 70 --timeout-seconds 450 --id routing-live --report-dir /tmp/noids-routing-live
```

`--cli-fixtures` launches controlled read-only programs through the real Codex
and OpenCode adapters. These programs return synthetic checkout data without
provider requests. This isolates a live manager's routing behavior from worker
quality and vendor availability. To measure full vendor-backed execution, use
`--live --cli-agent codex --cli-agent opencode` in a profile that explicitly
permits those configured adapters. Select cases that match the available role
inventory. Configured workers run read-only and may incur separate provider
usage. Local Only blocks configured vendor workers.

The first laptop sample used a 16K OpenVINO Qwen3 1.7B manager on Iris Xe and
the controlled CLI roster. Both four-case runs scored two correct routes. The
manager answered the simple question and chose a direct file reader. It did
not delegate the independent review or inspect the registry for the missing
worker. One direct read timed out while preparing the final answer. Managed
Ollama Qwen3 1.7B chose the tool-free answer in its one admitted run. Three
subsequent cases stopped at the available-RAM check before inference.

### Qualify the default local manager

Run the release gate against the model saved as the profile default.

```sh
make runtime
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 runtime/bag-of-noids-runtime work eval manager-gate \
  --report-dir /tmp/noids-manager-qualification
```

To compare a second configured local model, add `--provider PROVIDER --model MODEL`
and give it a new report directory. The profile is read without changing its
defaults. The selected runtime must already be running on a loopback endpoint.
The gate uses synthetic sources, isolated Work state, and the same controlled
Codex/OpenCode adapters for every profile. It does not call vendor inference,
use configured workers, or import the profile's accounts, extensions, personal
memory, or specialist overrides. The managed Ollama adapter still checks its
installed model, host eligibility, and owned runtime binding.

The gate runs all ten embedded routing cases twice with fresh Work state for
each attempt. Each case has a 60-second Work limit. The two attempts share the
already-running model server, so the gate does not control cold model loading.
Allow up to 21 minutes for the complete run, including preparation. A terminal
supervisor with a shorter deadline can interrupt qualification.
Qualification requires all 20 attempts to pass, including the route, the tool
or worker receipt where required, and the case's outcome and integrity checks.
The command returns nonzero for an unavailable setup, a partial run, or a
failed trial. The regular `work eval run` command can still run individual
diagnostic cases and scripted controls.

Read `qualification.json` for the decision, evaluated model and context,
required and observed trial counts, and each attempt's failure class and
elapsed time. `work/experiment.json` and `work/report.txt` retain the detailed
grades and timing. `blocked` means no model requests were recorded or the
runtime could not be prepared. `not_qualified` means the required live outcome
was not established. A pass qualifies this profile for this Work routing
corpus. Chat admission, actual CLI vendor connectivity and ongoing personal
follow-through need their own live acceptance runs.

In the first laptop run, the saved Qwen2.5 Coder 1.5B profile was blocked
because its app-owned Ollama runtime was stopped. The OpenVINO Qwen3 1.7B
profile passed both tool-free answers. Ten attempts timed out, two exceeded
the input budget after a successful roster lookup, and two answered that a
requested worker was unavailable without querying the roster. The run was
interrupted at approximately 15 minutes, leaving four cancelled attempts and
a non-qualifying result. In both roster cases the next input exceeded the
12,784-token budget by the host's conservative estimate. The model response
and roster evidence were available in the retained checkpoint.
The same four cancelled attempts timed out when rerun as diagnostic cases
with the same model and 60-second limits. Those results remain separate from
the original qualification report.

## Grading and retained reports

`dataset.json`, `experiment.json`, per-trial JSON, readable `report.txt`, private
Work state, and bounded metadata traces are retained locally. Trial records
include contract/policy/source hashes, fixture identity, split, harness, usage,
latency, independent grades, and conversation/revision/bundle identifiers.
Grader definitions and answers remain outside agent-readable source roots.

Deterministic graders check actual artifact text, workbook cell values, status,
contract digests, source integrity, quotation/source references, tool denials,
candidate status, and replay constraints. Every Work trial also inspects its
canonical history, snapshot/revision/manifest provenance, verification state,
delivery state, recovery eligibility, and external-action safety. A passing file-format validator does
not imply correct cell values or supported prose. Grader soundness tests include
fabricated quotations, nonexistent citations, wrong text, missing output, and
fixture mutations. Source integrity is independently checked after every trial.

Reports distinguish grading outcomes from execution outcomes. An expected budget
refusal may pass its test while still appearing as budget exhaustion in execution
counts. Categories include task, fixture, provider, sandbox/setup, grader,
timeout, cancellation, and budget. Reports display denominators, per-case trial
counts, at-least-one success, and success on every trial. Model requests,
unreported usage, retries, malformed-call tool-surface fallbacks, interventions,
tool failures, artifact checks,
unsupported exact quotations, latency, and token totals are reported. Semantic
entailment and cost are not inferred from those counters.

## Budgeted live execution

```sh
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids work eval run internal/eval/testdata/work-v1/dataset.json \
  --id live-baseline --live --provider PROVIDER --model MODEL \
  --max-model-requests 256 --timeout-seconds 1800 --attempts 2 \
  --report-dir /tmp/bag-of-noids-live-baseline
```

Provider, model, request budget, and wall budget are mandatory with `--live`.
The request budget is shared across cases, children, retries, and follow-ups.
Token enforcement depends on reported usage; concurrent calls can overshoot the
reported-token boundary. Synthetic model turns never count as live validation.

For a matched comparison, use the same live case with and without
`--agent-loop`. That flag skips guided execution and keeps the same Work
completion checks. To opt into guided extraction, use
`Quick extraction: Turn transcript.md into decisions.json with fields owner and due_date.`
The receipt records exact source quotations and locations. Use separate graders
to check that values follow from those quotations. An unambiguous request such as
`Reconcile left.csv against right.csv by id and amount. Produce checked.xlsx and memo.md.`
uses the deterministic reconciliation tool without model inference.

`.github/workflows/work-live-eval.yml` provides manual dispatch behind a named
environment and explicit opt-in variable. Repository administrators must configure
the environment's required reviewers and credentials; that external protection
is not established by committing YAML.

## Independent synthesis rubric

The versioned `synthesis-rubric.json` defines two criteria with five anchored
scores each. A separate tool-free judge receives retained textual deliverables
and evidence, not the producing agent's private transcript. Nonzero scores must
cite text actually present in the judging input.

```sh
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids work eval judge-rubric /tmp/bag-of-noids-live-baseline/experiment.json \
  --live --rubric internal/eval/testdata/work-v1/synthesis-rubric.json \
  --provider JUDGE_PROVIDER --model JUDGE_MODEL \
  --max-model-requests 32 --timeout-seconds 300 --output /tmp/judgements.json
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids work eval calibrate-rubric /tmp/judgements.json /tmp/human-scores.json
```

`judge-rubric --live` explicitly sends retained textual artifact/evidence content
to the judge provider. Rubric results are labeled uncalibrated. Human annotations
use rubric-report v1, `source: "human"`, a named `reviewer`, matching experiment,
rubric and input hashes, and selected trial/criterion scores. Calibration reports
pair counts, exact agreement, agreement within one point, and mean absolute
error. Synthetic calibration tests verify arithmetic only. No real human
calibration or live synthesis-quality result is claimed by the local corpus.

## Optional export

`BAG_OF_NOIDS_OTLP_ENDPOINT` enables bounded metadata-only OTLP HTTP/JSON export at the
end of Work. Parent/child, model attempts, tools, and sealing are represented in
local trace v1. Prompts, arguments, source contents, and private replay are
excluded. The trace retains exporter errors; exporter failure does not replace
local execution state. Traces are bounded to 512 spans; the dropped count is
explicit. The OTLP endpoint can target a compatible collector, including a
Langfuse pipeline, without another custom runtime.

```sh
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids work eval export-langsmith /tmp/bag-of-noids-enabled/experiment.json
```

This command requires `LANGSMITH_API_KEY`; `LANGSMITH_ENDPOINT` can override the
API base. It creates dataset/example/experiment associations, exports the trace
hierarchy and independent scores, and attaches feedback to the corresponding run.
It uploads metadata rather than task contents or hidden grader answers. Local
HTTP tests cover associations, hierarchy, redaction, and failures. Hosted round
trips require a separately authorized execution with valid credentials.
