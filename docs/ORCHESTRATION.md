# Bag of Noids orchestration

## Decision

Bag of Noids uses a user-facing manager with bounded specialists exposed as tools.
This is the common architecture across the official guidance for [OpenAI agent
orchestration](https://openai.github.io/openai-agents-python/multi_agent/),
[OpenCode agents](https://opencode.ai/docs/agents/), [Claude Code
subagents](https://code.claude.com/docs/en/sub-agents), and [LangChain
subagents](https://docs.langchain.com/oss/javascript/langchain/multi-agent/subagents).
There is no single cross-language industry-standard library behind those
products; the stable part is the manager-as-tools pattern.

The implementation lives in `internal/orchestrator` and uses Bag of Noids' existing
Go `agent.Model`, `agent.Tool`, event, permission, snapshot, and manifest
contracts. Bag of Noids does not add LangGraph or Google ADK as a second runtime.
LangGraph's own reference now recommends direct tool-calling supervisors over
the separate `langgraph-supervisor` helper, and [Google ADK for
Go](https://github.com/google/adk-go) would duplicate the agent loop Bag of Noids
already owns. A second runtime would split provider behavior, approvals,
logging, and evidence without adding a capability Bag of Noids currently lacks.

## Provider direction

Bag of Noids is a local personal assistant harness. It owns the conversation,
memory, task state, scheduling, tool permissions, approvals, and verification.
Users choose the engine for the main assistant in **Models → Orchestrator**.

Cloud API keys are a supported route today. The first subscription-backed release
targets two additional choices, each subject to live qualification.

| Subscription route | How it uses the user's subscription |
| --- | --- |
| **Sign in with ChatGPT** (planned) | The user authorizes Bag of Noids to use an eligible plan. Noids' Go runtime sends model requests to OpenAI's Responses API. |
| **Signed-in Codex CLI** | The user selects an installed Codex CLI that already has a ChatGPT login. Noids can use the CLI for grounded chat, tool-free Work routing, and a separately supervised worker. |

The first implementation is a Codex CLI pilot. Direct sign-in
through OpenAI's documented flow for local and open-source tools remains a
separate route. Reuse the Responses adapter where the plan-usage contract
permits it. Pi's direct sign-in is a reference for letting an existing account
power an independent harness. [Pi subscription documentation](https://docs.pi.dev/latest/subscriptions) · [OpenAI plan-usage integration](https://developers.openai.com/siwc/token-sharing-open-source) · [Responses preview requirements](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations)

For the CLI pilot, Noids uses Codex App Server with the selected native login.
Each model request has an ephemeral Codex thread. Worker requests receive the
relevant Noids conversation and tool results. Noids registers its tools on the
thread as Codex dynamic tools. Codex returns each call to Noids, which ends the
Codex turn there, validates the call and executes it through its existing tool
and approval loop. Codex runs in an isolated directory with its shell, apps,
plugins, hooks, and web search disabled. Models that Codex runs in code mode
only, such as GPT-6 Luna, see dynamic tools only as nested calls inside Codex's
JavaScript `exec` tool. A turn that offers Noids tools therefore enables Codex's
code-mode host, a V8 isolate without file system or network access, so those
calls can reach Noids. Turns without Noids tools keep it disabled. Tool turns also
opt into Codex's raw response events, which report each sample's token usage
before a call ends the turn. One Codex turn may take up to 10 minutes
(`codexTurnTimeoutSeconds`): when the router hands Work to Codex as the worker,
a reasoning model writing a whole file or tool in one turn routinely needs
several minutes, and the earlier 150-second bound failed such runs. The
selected model still orchestrates; the router may choose a configured worker
from another provider unless the run is pinned. The `cli_codex` specialist remains available for delegated
assignments. [Codex App Server](https://learn.chatgpt.com/docs/app-server) · [Current CLI adapters](SUBAGENTS_AND_CLI_INTEROP.md)

### Use a signed-in Codex CLI

Sign in to an installed Codex CLI with a ChatGPT login (`codex login`). On
macOS and Linux, Noids then lists the Codex models in the composer's model picker
under **Codex**, alongside API-key and local providers, and runs them through
the same Noids tool and approval loop. No environment switch is needed.
Local-only inference mode hides them, because Codex uses hosted inference.

Listing the models never starts Codex. Noids checks only that the binary is on
its PATH and that the active `CODEX_HOME` holds a private ChatGPT login. The
list is the models Noids knows the context window for, plus any others the CLI
reported the last time Noids asked. Noids asks Codex (`model/list`) in the
background only when a Codex run starts, at most every ten minutes. It stages
the login only for the child process.

Optional launch settings remain for evaluation:
`BAG_OF_NOIDS_CODEX_ORCHESTRATOR_MODEL` picks the default model and adds it
to the picker. `BAG_OF_NOIDS_CODEX_ORCHESTRATOR_EFFORT` sets the reasoning
effort for interactive and scheduled inference.

```sh
codex login status
BAG_OF_NOIDS_CODEX_ORCHESTRATOR_EFFORT=xhigh make run
```

The route handles text chat, foreground Work, and Work dispatched by Noids'
local scheduler. Choose a route with image or native PDF support when a task
needs those inputs.

On 9 December 2026, with Codex CLI 0.174.0 and no environment switch, an
isolated profile listed all eight Codex models. After selecting
`gpt-6.2-sol`, a chat request called a user-installed extension tool through
Noids' per-call review and answered with its result.

On 2 December 2026, Codex CLI 0.172.0 on macOS used a ChatGPT Pro login
to run GPT-6 Luna at `xhigh` from the Noids browser without an API key.
The isolated fixture produced a cited Markdown draft in 68 seconds of Work
time. A read-only continuation recovered the source fact and denied a read
outside the workspace in 44 seconds of Work time. The Work traces reported
139,877 input and 1,207 output tokens for the draft, and 66,571 input and 1,317
output tokens for the continuation. The user-facing stop control also stopped
an in-flight run. Lower-plan eligibility still needs live qualification.

Noids owns reviewed schedules, due times, job leases, missed runs, source
access, Work tools, action approvals, and delivery. The scheduler submits a
bounded model request through the same adapter used by chat. A literal
reminder runs entirely in Noids. A web page watch captures and fingerprints its
reviewed page in Noids before asking the model to assess a changed capture.
Scheduled connected work uses the saved read scope and stages drafts for
foreground review. [Job authority and page watches](JOBS.md#authority-boundary)

### Scheduled Work comparison

The local browser saved a reviewed one-time reminder before shutdown. The
supervisor caught it up about three seconds after it was due. The inbox had
one delivery after a second restart, with zero model requests.

The following runs used the signed-in Codex CLI with GPT-6 Luna on ChatGPT Pro.
The public page transport and Gmail account were controlled fixtures. Each
effort used the same source content, notification condition, read scope, and
reviewed 220,000-token run limit. Times below are Work attempt durations.

| Effort | Page watch | Connected draft |
| --- | --- | --- |
| `low` | Passed, 9.5 s initial check and 6.9 s changed check | Stopped by the run budget after 84.7 s, with no external write |
| `medium` | Passed, 11.4 s initial check and 7.0 s changed check | Passed, 50.2 s, 109,156 input and 662 output tokens |
| `xhigh` | Passed, 10.8 s initial check and 9.9 s changed check | Passed, 47.4 s, 110,524 input and 1,298 output tokens |

Each page run skipped both unchanged captures without inference and surfaced
one cited inbox alert after the page changed. Both successful connected runs
created a verified, unsent draft from the reviewed read operation. Use
`medium` as the starting point when one Noids instance runs both kinds of task.
Use `low` for a watch-only evaluation. These are single fixture runs on one
account. Repeat the comparison before setting a general default.

```sh
for effort in low medium xhigh; do
  NOIDS_RUN_LIVE_CODEX_SCHEDULES=1 \
    BAG_OF_NOIDS_CODEX_ORCHESTRATOR_MODEL=gpt-6-luna \
    BAG_OF_NOIDS_CODEX_ORCHESTRATOR_EFFORT="$effort" \
    go test ./cmd/bag-of-noids -run '^TestLiveCodexScheduledWork$' -count=1 -v
done
```

Both subscription routes require **Allow cloud inference**. The CLI runs on the
user's machine and uses hosted inference. Show the selected account or login
status and how usage is charged. A missing login, incompatible model, exhausted
allowance, or unavailable CLI should surface a recoverable error and let the user
choose another configured route explicitly.

### Qualification for release

- Run the entry-plan gate with a CLI already signed in on the intended lowest
  plan. It checks the actual signed-in plan before making model requests and
  requires both a quiet/changed page watch and a connected draft to succeed.
  For example, to qualify a Plus account:

  ```sh
  NOIDS_CODEX_EXPECTED_PLAN=plus \
    BAG_OF_NOIDS_CODEX_ORCHESTRATOR_MODEL=gpt-6-luna \
    BAG_OF_NOIDS_CODEX_ORCHESTRATOR_EFFORT=medium \
    go test ./cmd/bag-of-noids -run '^TestLiveCodexEntryPlanQualification$' -count=1 -v
  ```

- Exercise each route without an API key. Verify the selected account can use
  the route and record the lowest plan tested successfully. Try GPT-6 Luna at
  `xhigh` where the account exposes that model and effort. Record the accepted
  configuration alongside latency and usage. [Plan eligibility](https://learn.chatgpt.com/docs/sign-in-with-chatgpt) · [Luna model reference](https://developers.openai.com/api/docs/models/gpt-6-luna)
- Use each route through the browser's main chat. Have the assistant read a
  selected source with a Noids tool, create a verified draft, and pick it up in a
  later turn using Noids' saved context. Exercise one bounded delegation and one
  denied permission through the same main assistant.
- Verify cancellation and recovery when authentication or quota runs out. Test
  scheduled execution separately across restart, quiet and changed inputs,
  and reviewed read-and-draft work.

Local chat models were removed on 17 December 2026; Bag of Noids runs on the
coding subscription or API key you already have. Claude Code as a main
assistant engine is future exploration.


### Use any model Pi is signed in to

With the Pi coding agent (0.85 or later) installed and on Noids' PATH, every
model Pi can use with your current logins appears in the model picker under
**Pi**. That covers subscription logins Pi supports (Claude Pro/Max, ChatGPT,
GitHub Copilot, OpenRouter), API keys Pi knows, and local servers configured in
Pi. The names are `<pi provider>/<model>`, for example
`openai-codex/gpt-5.6-luna`.

Noids does not run Pi's agent. It keeps one Node process running a small bridge
(`internal/cliagent/pi_bridge.mjs`). The bridge calls Pi's own model runtime
for one model request at a time, with Noids' tool definitions. Pi resolves and
refreshes its logins. The assistant message comes back to Noids with any tool
calls unexecuted. Noids runs each call through its own tool and approval loop,
then sends the result in the next request. A tool the turn did not offer is
rejected. Pi's exact assistant message is kept as replay data, so its
reasoning state carries over. History written by another model is converted
to Pi's message format.

Listing the models reads Pi's local catalogue and login state through the
bridge. It makes no model request. The list is cached for ten minutes. Context
windows come from Pi's catalogue.

Hosted Pi models are subject to Noids' cloud-inference check. Local-only mode
lists only Pi models whose endpoint is on this machine.

Pi's catalogue lists every model of a provider you are signed in to,
including models your plan may reject. For that reason, only your selected Pi
model is used for Work. Other Pi models never join Noids' automatic worker
routing. `BAG_OF_NOIDS_PI=off` turns the route off.

The bridge runs outside Noids' sandbox. It needs network access and write
access to Pi's login file, because Pi refreshes tokens there. It never runs a
tool. Using a subscription login through a third-party app is governed by
that provider's terms; some providers restrict it.

On 9 December 2026, with Pi 0.85.1 and a ChatGPT login, an isolated profile
listed Pi's eight `openai-codex` models. With `openai-codex/gpt-5.6-luna`
selected, a chat called a user-installed extension tool through Noids'
per-call review and answered with its result.

## Runtime shape

```text
user objective
      |
      v
Orchestrator ── complexity and configured worker model
      |
      v
Supervised Work worker ── Noids tools, permissions, approvals, and verification
      |
      +── bounded specialists when the task needs them
      |
      v
final answer + sealed artifacts
```

The selected orchestrator answers reasoning-only chat and routes Work by
complexity and suitable configured model. The supervised Work worker receives
the task context and owns model-directed tool calls, including filesystem
operations, web search, MCP, browser use, and connector actions. Noids enforces
the same permission and review rules for the worker, retains the resulting
evidence, and returns the outcome in the owning chat. A single eligible model
can serve both roles through separate invocations. Scheduled model bindings
and provider-specific computer sessions keep their selected worker model.

Within a Work worker, bounded specialists start with fresh context unless a
retained result is explicitly selected using `continue`. Specialist tools are
scoped to their assignment. Noids owns scheduling and approval decisions.

## Registry: one manager type, two backends

`orchestrator.Specialist` is the only manager-visible type. `delegate_agents`,
`start_agent`, durable tasks, budgets, and `continue` do not branch on how a
child executes. Constructors name the two backends:

| Constructor | Backend | When to use | Result fields |
| --- | --- | --- | --- |
| `LLMSpecialist` | `llm` | Narrow in-process tools on frozen Work roots | `summary`, `steps`, `usage`; artifact and baseline hashes stay empty unless a caller wraps `Run` |
| `HostedSpecialist` | `hosted` | An isolated host engine | Same `Result` fields; Code fills `artifact_path` / hashes when it retains a `.patch` |

Host policy is the same for every registered specialist:

- no recursive `delegate_agents` / supervisor tools
- no publish tools
- no nested Code scouts (`delegate_readonly`) or writers (`delegate_writer`, `delegate_writers`)
- a shared request/token/wall budget across the manager and children
- `work_roles` may only select a provider/model pair and narrow `max_steps`

Work's `code` child is `HostedSpecialist("code", ...)`. It runs `internal/codeexec` against a private Git copy of the frozen snapshot and omits scout/writer delegation. Nested coding agents are not a Work specialist capability.

## Current specialists

| Specialist | Backend | Trigger | Authority | Returned result |
| --- | --- | --- | --- | --- |
| `source_researcher` | LLM | A focused source question benefits from separate context | Read/list/search the immutable `source/...` snapshot | Concise findings with exact paths and uncertainty |
| `artifact_reviewer` | LLM | Staged output needs independent contract review | Read frozen source, prior output, and staged output; call `artifact_status` | Prioritized defects and validation evidence |
| `code` | Hosted | The Work objective contains a bounded implementation task | Run Bag of Noids Code against a private Git repository copied from the exact source snapshot | Summary, changed paths, and a retained `.patch` artifact |
| `claim_verifier` | LLM | Claims need independent quotation checks | Selected evidence catalog | Unsupported and conflicting claims; quote match is not entailment |
| `connected_researcher` | LLM | Selected services or allowed web need a separate read | Read-only connector/web evidence | Evidence IDs and missing-source disclosure |
| `spreadsheet_analyst` | LLM | Tables or documents need cell-level inspection | `inspect_table`, `extract_document` on frozen source | Row/cell evidence without writes |
| `goal_reviewer` | LLM | An active goal needs a comparison of current context, prior turns, saved knowledge, follow-ups, and frozen source | Read-only goal snapshot, source, and scoped knowledge tools | Changes, next action, blockers, and record/source IDs |

The Code specialist never edits the user's source and is not directly
user-facing. Strict sandboxing, denied network, no recursive writer/scout
delegation, and `git diff --check` are invariant defaults. The user may add
project verifiers, scopes, a profile, setup commands, exact command grants, or
literal command-prefix grants. LSP, MCP, extensions, HTTP research, browser,
and terminal access remain absent unless explicitly granted for that Work run;
project trust and stored configuration are still required underneath the
grant. The manager receives this envelope as read-only host policy and cannot
widen it through `delegate_agents`.

## Bounds and evidence

- One manager receives at most eight specialist invocations per run.
- One call can schedule one to three independent tasks concurrently.
- Tasks are limited to 8 KiB and summaries to 16 KiB.
- Each invocation has a stable ID, task digest, output digest, status, step
  count, and timestamps.
- A returned patch is bound to its path and SHA-256 digest in `manifest.json`.
- Full private specialist transcripts are not copied into portable artifacts.
- A specialist failure is contained and reported to the manager; it does not
  itself decide whether the parent outcome contract passed.

These controls follow the delegation advice in OpenAI's [latest-model
guide](https://developers.openai.com/api/docs/guides/latest-model): give
subagents narrow responsibilities, explicit tools, and clear completion
conditions instead of treating delegation as unconstrained autonomy.

## Durable tasks and additional roles

`start_agent`, `inspect_agent`, `await_agent`, and `cancel_agent` expose the same
supervisor used by `delegate_agents`. Each task has a global run/task ID,
parentage, role configuration, selected input, source/policy hashes, dependencies,
budget, attempt, timestamps, typed failure category, and retained result. Records
are written at lifecycle transitions, independently of other children finishing.
Dependencies name existing tasks only; forward references and cycles are rejected.
Cancellation includes dependent subtrees; waits have explicit deadlines.

The specialists in the closed registry are listed above. Exact quotation
checks are distinct from semantic support. No document-design persona was added
without a measured need.

Settings `work_roles` version-1 entries select per-role provider/model pairs and
narrow step limits. Configured routing is recorded in effective policy and task
evidence. A shared request/token/wall budget covers the entire tree and retries.
The browser app and Work headless controls inspect the same live tasks.
The `bag-of-noids ...` commands below are private backend shorthand: use
`BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids ...` from a
source checkout. See [Development](DEVELOPMENT.md). `bag-of-noids work tasks RUN`
inspects retained records without taking ownership. Completed parent-revision
tasks can be explicitly continued by global ID; interrupted outcomes require
inspection. `bag-of-noids work activity` joins running Work records, retained
specialist checkpoints, and pending decision IDs in one read-only developer view;
stale run records are labeled and their task status is only a checkpoint.
Interactive `/activity` shows this Work view alongside the selected goal's
checks, or shows Work alone when no goal is selected.
`bag-of-noids work cancel-task RUN_ID TASK_ID` requests cancellation of an
active specialist and its descendants from another terminal; it does not stop
the parent Work run. Inspect its retained status to confirm cancellation.
`bag-of-noids work steer-task RUN_ID TASK_ID TEXT` queues a bounded instruction for an
active LLM specialist. The runner applies it at the next model boundary if
the specialist continues. Hosted Code specialists reject live steering.
See [current bounds](WORK_DEPTH.md), [migration/recovery](WORK_DEPTH_MIGRATIONS.md),
and [matched evaluation](WORK_EVALUATION.md).

## Specialist model assignments

Models → Specialists now provides a model selector and step limit for each native
research/review role. Choose a configured cloud/local model or inherit the
orchestrator, inspect the exact assignment, then save. Reviews are single-use,
expire after five minutes and reject a concurrent role change. The same capability
is available conversationally through `specialist_model`; it uses foreground review.
The Models inspector includes saved provider model IDs as well as curated choices.

Assignments affect subsequent tasks, including subsequent scheduled runs. Active
runs retain their captured models. They do not grant tools, account access, more
shared budget or a different CLI login. Code/CLI assignments remain separate:
local Codex continues to use the configured local CLI and its own login. Existing
DAG dependencies, retained results, continuation, cancellation and aggregate usage
limits remain the coordination mechanisms; selecting models does not create a
second orchestration engine. Model/tool compatibility must still be tested per
provider, especially for local models.
